package cloudflared

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"sublink/models"
	"sublink/utils"
)

const (
	settingEnabledKey = "cloudflared_enabled"
	settingTokenKey   = "cloudflared_tunnel_token_encrypted"
	maxMessageLength  = 2000
	initialRetryDelay = 5 * time.Second
	maxRetryDelay     = time.Minute
	stableRunTime     = 2 * time.Minute
)

// Config 描述 Cloudflare Tunnel 的持久化配置。
type Config struct {
	Enabled     bool   `json:"enabled"`
	HasToken    bool   `json:"hasToken"`
	MaskedToken string `json:"maskedToken"`
	RawToken    string `json:"-"`
}

// Status 描述 cloudflared 当前安装、配置和进程状态。
type Status struct {
	Installed    bool   `json:"installed"`
	Path         string `json:"path"`
	Version      string `json:"version"`
	Running      bool   `json:"running"`
	Retrying     bool   `json:"retrying"`
	Enabled      bool   `json:"enabled"`
	HasToken     bool   `json:"hasToken"`
	MaskedToken  string `json:"maskedToken"`
	LastMessage  string `json:"lastMessage"`
	LastError    string `json:"lastError"`
	CommandLabel string `json:"commandLabel"`
}

// Manager 托管单个 cloudflared 子进程。
type Manager struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	cancel      context.CancelFunc
	done        chan struct{}
	retryTimer  *time.Timer
	stopping    bool
	lastMessage string
	lastError   string
}

var defaultManager = &Manager{}

// DefaultManager 返回全局 cloudflared 管理器。
func DefaultManager() *Manager {
	return defaultManager
}

// LoadConfig 从系统设置中读取 Cloudflare Tunnel 配置。
func LoadConfig() (Config, error) {
	enabled := strings.TrimSpace(settingValue(settingEnabledKey)) == "true"
	encryptedToken := strings.TrimSpace(settingValue(settingTokenKey))
	config := Config{Enabled: enabled, HasToken: encryptedToken != ""}
	if !config.HasToken {
		return config, nil
	}

	token, err := models.DecryptUserAISecret(encryptedToken)
	if err != nil {
		return Config{}, err
	}
	config.RawToken = token
	config.MaskedToken = models.MaskSecret(token)
	return config, nil
}

// SaveEnabled 保存是否允许启动 cloudflared。
func SaveEnabled(enabled bool) error {
	return models.SetSetting(settingEnabledKey, fmt.Sprintf("%t", enabled))
}

// SaveToken 加密保存 Cloudflare Tunnel token。
func SaveToken(token string) error {
	trimmed := normalizeToken(token)
	if trimmed == "" {
		return errors.New("cloudflare tunnel token 不能为空")
	}
	encrypted, err := models.EncryptUserAISecret(trimmed)
	if err != nil {
		return err
	}
	return models.SetSetting(settingTokenKey, encrypted)
}

// ClearToken 清空已保存的 Cloudflare Tunnel token。
func ClearToken() error {
	return models.SetSetting(settingTokenKey, "")
}

// AutoStart 在应用启动时根据页面保存的配置启动 cloudflared。
func AutoStart() {
	config, err := LoadConfig()
	if err != nil {
		utils.Error("[cloudflared] 加载配置失败: %v", err)
		return
	}
	if !config.Enabled || !config.HasToken {
		return
	}
	if err := defaultManager.start("", false); err != nil {
		utils.Error("[cloudflared] 自动启动失败: %v", err)
	}
}

// Status 返回当前 cloudflared 状态。
func (m *Manager) Status() Status {
	path, installed := lookupCloudflared()
	version := ""
	if installed {
		version = cloudflaredVersion(path)
	}
	config, err := LoadConfig()
	status := Status{
		Installed:    installed,
		Path:         path,
		Version:      version,
		CommandLabel: "cloudflared tunnel --no-autoupdate run",
	}
	if err == nil {
		status.Enabled = config.Enabled
		status.HasToken = config.HasToken
		status.MaskedToken = config.MaskedToken
	} else {
		status.LastError = err.Error()
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	status.Running = m.cmd != nil
	status.Retrying = m.retryTimer != nil
	status.LastMessage = m.lastMessage
	if status.LastError == "" {
		status.LastError = m.lastError
	}
	return status
}

// Start 启动 cloudflared。token 非空时会先加密保存并启用自动启动。
func (m *Manager) Start(token string) error {
	return m.start(token, true)
}

func (m *Manager) start(token string, persist bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != nil || m.retryTimer != nil {
		return errors.New("cloudflared 已在运行或等待重试")
	}

	normalized := normalizeToken(token)
	if normalized != "" && persist {
		if err := SaveToken(normalized); err != nil {
			return err
		}
	}
	if persist {
		if err := SaveEnabled(true); err != nil {
			return err
		}
	}

	config, err := LoadConfig()
	if err != nil {
		return err
	}
	if normalized != "" {
		config.RawToken = normalized
		config.HasToken = true
		config.MaskedToken = models.MaskSecret(normalized)
	}

	if !config.HasToken || strings.TrimSpace(config.RawToken) == "" {
		return errors.New("请先填写 Cloudflare Tunnel token")
	}

	m.lastError = ""
	if err := m.startProcessLocked(config.RawToken, initialRetryDelay); err != nil {
		m.lastError = redact(err.Error(), config.RawToken)
		if config.Enabled {
			m.scheduleRetryLocked(initialRetryDelay)
		}
		return errors.New(m.lastError)
	}
	return nil
}

func (m *Manager) startProcessLocked(token string, retryDelay time.Duration) error {
	path, installed := lookupCloudflared()
	if !installed {
		return errors.New("未找到 cloudflared，请先安装 cloudflared 或使用内置 cloudflared 的 Docker 镜像")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, path, "tunnel", "--no-autoupdate", "run")
	cmd.Env = cloudflaredEnv(token)
	return m.startCommandLocked(cmd, cancel, token, retryDelay)
}

func (m *Manager) startCommandLocked(cmd *exec.Cmd, cancel context.CancelFunc, token string, retryDelay time.Duration) error {
	// Drain both streams before recording the exit, including a final partial line.
	stdout, stdoutWriter := io.Pipe()
	stderr, stderrWriter := io.Pipe()
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		_ = stdoutWriter.Close()
		_ = stderrWriter.Close()
		_ = stdout.Close()
		_ = stderr.Close()
		return err
	}

	m.cmd = cmd
	m.cancel = cancel
	m.done = make(chan struct{})
	m.stopping = false
	m.lastMessage = "cloudflared 正在启动"
	done := m.done
	startedAt := time.Now()
	var output sync.WaitGroup
	output.Go(func() {
		defer func() { _ = stdout.Close() }()
		m.scanOutput(stdout, token, false)
	})
	output.Go(func() {
		defer func() { _ = stderr.Close() }()
		m.scanOutput(stderr, token, true)
	})
	go func() {
		err := cmd.Wait()
		_ = stdoutWriter.Close()
		_ = stderrWriter.Close()
		output.Wait()
		cancel()
		m.processExited(done, err, token, startedAt, retryDelay)
	}()
	return nil
}

// Stop 停止当前 cloudflared 子进程，并关闭自动启动。
func (m *Manager) Stop() error {
	return m.stop(true)
}

// Shutdown 停止当前 cloudflared 子进程，但保留自动启动配置。
func (m *Manager) Shutdown() error {
	return m.stop(false)
}

func (m *Manager) stop(disableAutostart bool) error {
	m.mu.Lock()
	if disableAutostart {
		if err := SaveEnabled(false); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	if m.retryTimer != nil {
		m.retryTimer.Stop()
		m.retryTimer = nil
	}
	if m.cmd == nil {
		m.lastMessage = "cloudflared 未运行"
		m.mu.Unlock()
		return nil
	}
	cmd := m.cmd
	done := m.done
	cancel := m.cancel
	m.stopping = true
	m.lastMessage = "正在停止 cloudflared"
	m.mu.Unlock()

	if cmd.Process != nil {
		if err := cmd.Process.Signal(os.Interrupt); err != nil && cancel != nil {
			cancel()
		}
	} else if cancel != nil {
		cancel()
	}

	select {
	case <-done:
		return nil
	case <-time.After(5 * time.Second):
		if cancel != nil {
			cancel()
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
		return nil
	}
}

func (m *Manager) processExited(done chan struct{}, err error, token string, startedAt time.Time, retryDelay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer close(done)
	m.cmd = nil
	m.cancel = nil
	m.done = nil
	if m.stopping {
		m.lastMessage = "cloudflared 已停止"
		m.stopping = false
		return
	}
	exitMessage := "cloudflared 意外退出，退出码 0"
	if err != nil {
		exitMessage = redact(err.Error(), token)
	}
	utils.Error("[cloudflared] %s", exitMessage)
	if m.lastError == "" {
		m.lastError = exitMessage
	}
	if time.Since(startedAt) >= stableRunTime {
		retryDelay = initialRetryDelay
	}
	m.scheduleRetryLocked(retryDelay)
}

func (m *Manager) scheduleRetryLocked(delay time.Duration) {
	m.lastMessage = fmt.Sprintf("cloudflared 将在 %s 后重试", delay)
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.retryTimer != timer {
			return
		}
		m.retryTimer = nil

		config, err := LoadConfig()
		if err == nil && (!config.Enabled || !config.HasToken) {
			m.lastMessage = "cloudflared 已停止"
			return
		}
		nextDelay := min(delay*2, maxRetryDelay)
		if err == nil {
			err = m.startProcessLocked(config.RawToken, nextDelay)
		}
		if err != nil {
			message := redact(err.Error(), config.RawToken)
			utils.Error("[cloudflared] 重试失败: %s", message)
			if m.lastError == "" {
				m.lastError = message
			}
			m.scheduleRetryLocked(nextDelay)
		}
	})
	m.retryTimer = timer
}

func (m *Manager) scanOutput(reader io.Reader, token string, stderr bool) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 64*1024)
	for scanner.Scan() {
		message := redact(scanner.Text(), token)
		if message == "" {
			continue
		}
		// cloudflared writes ordinary structured logs to stderr as well.
		level := connectorLogLevel(message)
		switch level {
		case "trace", "debug":
			continue
		case "", "error", "fatal", "panic":
			if level != "" || stderr {
				m.mu.Lock()
				m.lastError = truncateMessage(message)
				m.mu.Unlock()
				utils.Error("[cloudflared] %s", message)
				continue
			}
		}
		m.mu.Lock()
		m.lastMessage = truncateMessage(message)
		m.mu.Unlock()
		if level == "warn" {
			utils.Warn("[cloudflared] %s", message)
		} else {
			utils.Info("[cloudflared] %s", message)
		}
	}
	if err := scanner.Err(); err != nil {
		utils.Warn("[cloudflared] 读取日志失败: %v", err)
		_, _ = io.Copy(io.Discard, reader)
	}
}

func connectorLogLevel(message string) string {
	if strings.HasPrefix(message, "{") {
		var entry struct {
			Level string `json:"level"`
		}
		if json.Unmarshal([]byte(message), &entry) == nil {
			return entry.Level
		}
	}
	_, rest, _ := strings.Cut(message, " ")
	level, _, _ := strings.Cut(rest, " ")
	switch level {
	case "TRC":
		return "trace"
	case "DBG":
		return "debug"
	case "INF":
		return "info"
	case "WRN":
		return "warn"
	case "ERR":
		return "error"
	case "FTL", "PNC":
		return "fatal"
	default:
		return ""
	}
}

func redact(message, token string) string {
	if token != "" {
		message = strings.ReplaceAll(message, token, "[REDACTED]")
	}
	return redactAssignment(message, "TUNNEL_TOKEN=")
}

func cloudflaredEnv(token string) []string {
	env := []string{"TUNNEL_TOKEN=" + token}
	for _, key := range []string{"PATH", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func redactAssignment(message, marker string) string {
	idx := strings.Index(message, marker)
	if idx == -1 {
		return message
	}
	start := idx + len(marker)
	end := start
	for end < len(message) && !strings.ContainsRune(" \t\r\n'\"", rune(message[end])) {
		end++
	}
	return message[:start] + "[REDACTED]" + message[end:]
}

func lookupCloudflared() (string, bool) {
	if info, err := os.Stat("/usr/local/bin/cloudflared"); err == nil && !info.IsDir() {
		return "/usr/local/bin/cloudflared", true
	}
	path, err := exec.LookPath("cloudflared")
	if err != nil {
		return "", false
	}
	return path, true
}

func cloudflaredVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	output, err := exec.CommandContext(ctx, path, "version").CombinedOutput()
	if err != nil {
		return ""
	}
	return parseVersionOutput(string(output))
}

func parseVersionOutput(output string) string {
	line := strings.TrimSpace(output)
	if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	fields := strings.Fields(line)
	for i, field := range fields {
		if strings.EqualFold(field, "version") && i+1 < len(fields) {
			return fields[i+1]
		}
	}
	return line
}

func settingValue(key string) string {
	value, _ := models.GetSetting(key)
	return strings.TrimSpace(value)
}

func normalizeToken(token string) string {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return ""
	}
	parts := strings.Fields(trimmed)
	if len(parts) > 0 {
		return strings.TrimSpace(parts[len(parts)-1])
	}
	return trimmed
}

func truncateMessage(message string) string {
	trimmed := strings.TrimSpace(message)
	if len(trimmed) <= maxMessageLength {
		return trimmed
	}
	return trimmed[:maxMessageLength] + "..."
}
