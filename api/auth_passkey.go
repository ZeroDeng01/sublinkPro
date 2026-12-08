package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sublink/models"
	"sublink/utils"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	passkeyPurposeRegister = "register"
	passkeyPurposeLogin    = "login"
)

type passkeyItemResponse struct {
	ID             int        `json:"id"`
	Name           string     `json:"name"`
	Transports     []string   `json:"transports"`
	BackupEligible bool       `json:"backupEligible"`
	BackupState    bool       `json:"backupState"`
	SignCount      uint32     `json:"signCount"`
	LastUsedAt     *time.Time `json:"lastUsedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
}

type beginPasskeyRegistrationRequest struct {
	Password string `json:"password" binding:"required"`
	Code     string `json:"code"`
}

type finishPasskeyRegistrationRequest struct {
	ChallengeID string          `json:"challengeId" binding:"required"`
	Name        string          `json:"name"`
	Credential  json.RawMessage `json:"credential" binding:"required"`
}

type renamePasskeyRequest struct {
	Name string `json:"name" binding:"required"`
}

type deletePasskeyRequest struct {
	Password string `json:"password" binding:"required"`
	Code     string `json:"code"`
}

type updatePasskeySettingsRequest struct {
	SessionTTLDays int `json:"sessionTtlDays"`
}

type beginPasskeyLoginRequest struct {
	Username string `json:"username"`
}

type finishPasskeyLoginRequest struct {
	ChallengeID string          `json:"challengeId" binding:"required"`
	Credential  json.RawMessage `json:"credential" binding:"required"`
}

func toPasskeyItemResponse(pk models.UserPasskey) passkeyItemResponse {
	return passkeyItemResponse{
		ID:             pk.ID,
		Name:           pk.Name,
		Transports:     models.SplitPasskeyTransports(pk.Transports),
		BackupEligible: pk.BackupEligible,
		BackupState:    pk.BackupState,
		SignCount:      pk.SignCount,
		LastUsedAt:     pk.LastUsedAt,
		CreatedAt:      pk.CreatedAt,
	}
}

func isLocalhostHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func extractHostname(hostPort string) string {
	hostPort = strings.TrimSpace(hostPort)
	if hostPort == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(hostPort); err == nil {
		return strings.Trim(h, "[]")
	}
	return strings.Trim(hostPort, "[]")
}

// resolveWebAuthnConfig 根据当前请求（及可选环境变量）解析合法的 WebAuthn RP 配置
func resolveWebAuthnConfig(c *gin.Context) (*webauthn.Config, error) {
	envRPID := strings.TrimSpace(os.Getenv("SUBLINK_WEBAUTHN_RP_ID"))
	envOriginsRaw := strings.TrimSpace(os.Getenv("SUBLINK_WEBAUTHN_RP_ORIGINS"))

	reqHost := strings.TrimSpace(c.GetHeader("X-Forwarded-Host"))
	if reqHost != "" {
		if idx := strings.Index(reqHost, ","); idx >= 0 {
			reqHost = strings.TrimSpace(reqHost[:idx])
		}
	}
	if reqHost == "" {
		reqHost = strings.TrimSpace(c.Request.Host)
	}
	reqHostname := extractHostname(reqHost)

	proto := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
	if proto != "" {
		if idx := strings.Index(proto, ","); idx >= 0 {
			proto = strings.TrimSpace(proto[:idx])
		}
	}
	if proto == "" {
		if c.Request.TLS != nil {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	proto = strings.ToLower(proto)

	origins := make([]string, 0, 2)
	if envOriginsRaw != "" {
		for _, item := range strings.Split(envOriginsRaw, ",") {
			if trimmed := strings.TrimRight(strings.TrimSpace(item), "/"); trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}

	originHeader := strings.TrimRight(strings.TrimSpace(c.GetHeader("Origin")), "/")
	if len(origins) == 0 {
		if originHeader != "" {
			parsed, err := url.Parse(originHeader)
			if err != nil || parsed.Scheme == "" || parsed.Host == "" {
				return nil, fmt.Errorf("无效的请求来源 Origin")
			}
			originHost := extractHostname(parsed.Host)
			originScheme := strings.ToLower(parsed.Scheme)
			if originScheme != "https" && (originScheme != "http" || !isLocalhostHost(originHost)) {
				return nil, fmt.Errorf("通行密钥（Passkey）仅支持在 HTTPS 或 localhost 环境下使用")
			}
			if reqHostname != "" && !strings.EqualFold(originHost, reqHostname) {
				// 允许同站点子域在显式配置 RPID 时使用
				if envRPID == "" || !strings.HasSuffix(strings.ToLower(originHost), "."+strings.ToLower(envRPID)) {
					return nil, fmt.Errorf("请求来源与当前站点域名不匹配")
				}
			}
			origins = append(origins, originHeader)
			if reqHostname == "" {
				reqHostname = originHost
			}
		} else if reqHost != "" {
			if proto != "https" && (proto != "http" || !isLocalhostHost(reqHostname)) {
				return nil, fmt.Errorf("通行密钥（Passkey）仅支持在 HTTPS 或 localhost 环境下使用")
			}
			origins = append(origins, fmt.Sprintf("%s://%s", proto, reqHost))
		}
	}

	rpID := envRPID
	if rpID == "" {
		rpID = reqHostname
	}
	if rpID == "" || len(origins) == 0 {
		return nil, fmt.Errorf("无法解析当前站点域名，请在 HTTPS 域名下访问或配置 SUBLINK_WEBAUTHN_RP_ID")
	}

	return &webauthn.Config{
		RPDisplayName:                     "SublinkPro",
		RPID:                              rpID,
		RPOrigins:                         origins,
		AttestationPreference:             protocol.PreferNoAttestation,
		ExtensionsUnsolicitedOutputPolicy: protocol.UnsolicitedOutputPolicyIgnore,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		},
	}, nil
}

func newWebAuthnForContext(c *gin.Context) (*webauthn.WebAuthn, error) {
	cfg, err := resolveWebAuthnConfig(c)
	if err != nil {
		return nil, err
	}
	return webauthn.New(cfg)
}

func savePasskeySession(username, purpose string, session *webauthn.SessionData) (string, error) {
	challengeID, err := generateChallengeID()
	if err != nil {
		return "", err
	}
	sessionBytes, err := json.Marshal(session)
	if err != nil {
		return "", err
	}
	expiresAt := time.Now().Add(models.PasskeyChallengeTTL)
	if !session.Expires.IsZero() {
		expiresAt = session.Expires
	}
	record := &models.PasskeyChallenge{
		ChallengeID:     challengeID,
		Username:        username,
		Purpose:         purpose,
		SessionDataJSON: string(sessionBytes),
		ExpiresAt:       expiresAt.Unix(),
	}
	if err := models.CreatePasskeyChallenge(record); err != nil {
		return "", err
	}
	return challengeID, nil
}

func loadAndConsumePasskeySession(challengeID, purpose string) (*models.PasskeyChallenge, *webauthn.SessionData, error) {
	record, err := models.ConsumePasskeyChallenge(strings.TrimSpace(challengeID), purpose, time.Now())
	if err != nil {
		return nil, nil, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal([]byte(record.SessionDataJSON), &session); err != nil {
		return nil, nil, fmt.Errorf("验证会话数据损坏")
	}
	return record, &session, nil
}

// GetPasskeyAuthStatus 公开接口：返回系统是否存在可用的通行密钥（不泄露用户名与数量）
func GetPasskeyAuthStatus(c *gin.Context) {
	utils.OkDetailed(c, "获取通行密钥登录状态成功", gin.H{
		"enabled": models.HasAnyPasskeys(),
	})
}

// BeginPasskeyLogin 公开接口：开始通行密钥登录（支持无用户名 discoverable 登录与指定用户名登录）
func BeginPasskeyLogin(c *gin.Context) {
	ip := c.ClientIP()
	limiter := GetLoginLimiter()
	if isBanned, banUntil := limiter.CheckBan(ip); isBanned {
		minutes := int(time.Until(banUntil).Minutes()) + 1
		utils.FailWithI18n(c, fmt.Sprintf("由于多次登录失败，IP已被封禁，请 %d 分钟后再试", minutes), "backend.auth.login.ipBanned", map[string]any{"minutes": minutes})
		return
	}

	var req beginPasskeyLoginRequest
	if c.Request.ContentLength > 0 {
		_ = c.ShouldBindJSON(&req)
	}

	if !models.HasAnyPasskeys() {
		utils.FailWithData(c, "当前尚未绑定通行密钥", gin.H{"errorType": "passkey"})
		return
	}

	wa, err := newWebAuthnForContext(c)
	if err != nil {
		utils.FailWithData(c, err.Error(), gin.H{"errorType": "passkey"})
		return
	}

	trimmedUsername := strings.TrimSpace(req.Username)
	var (
		assertion *protocol.CredentialAssertion
		session   *webauthn.SessionData
		target    string
	)

	if trimmedUsername != "" {
		user, findErr := models.FindUserByUsername(trimmedUsername)
		if findErr == nil {
			waUser, _, buildErr := models.BuildPasskeyWebAuthnUser(user)
			if buildErr == nil && len(waUser.Credentials) > 0 {
				assertion, session, err = wa.BeginLogin(waUser, webauthn.WithUserVerification(protocol.VerificationPreferred))
				target = user.Username
			}
		}
	}

	// 若未提供用户名或目标用户不可用，统一降级为无用户名 discoverable 挑战，防止用户名枚举
	if assertion == nil && err == nil {
		assertion, session, err = wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationPreferred))
		target = ""
	}
	if err != nil {
		utils.Error("生成通行密钥登录挑战失败: %v", err)
		utils.FailWithData(c, "生成通行密钥登录验证失败", gin.H{"errorType": "passkey"})
		return
	}

	challengeID, err := savePasskeySession(target, passkeyPurposeLogin, session)
	if err != nil {
		utils.Error("保存通行密钥登录挑战失败: %v", err)
		utils.FailWithData(c, "保存通行密钥登录验证失败", gin.H{"errorType": "passkey"})
		return
	}

	utils.OkDetailed(c, "通行密钥登录验证已准备就绪", gin.H{
		"challengeId": challengeID,
		"options":     assertion,
	})
}

// FinishPasskeyLogin 公开接口：校验通行密钥断言并签发 JWT（遵循自定义有效期，默认永久）
func FinishPasskeyLogin(c *gin.Context) {
	ip := c.ClientIP()
	limiter := GetLoginLimiter()
	if isBanned, banUntil := limiter.CheckBan(ip); isBanned {
		minutes := int(time.Until(banUntil).Minutes()) + 1
		utils.FailWithI18n(c, fmt.Sprintf("由于多次登录失败，IP已被封禁，请 %d 分钟后再试", minutes), "backend.auth.login.ipBanned", map[string]any{"minutes": minutes})
		return
	}

	var req finishPasskeyLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithData(c, "请求参数错误: "+err.Error(), gin.H{"errorType": "passkey"})
		return
	}

	challengeRecord, session, err := loadAndConsumePasskeySession(req.ChallengeID, passkeyPurposeLogin)
	if err != nil {
		utils.FailWithData(c, "通行密钥登录验证已过期，请重试", gin.H{"errorType": "passkey"})
		return
	}

	wa, err := newWebAuthnForContext(c)
	if err != nil {
		utils.FailWithData(c, err.Error(), gin.H{"errorType": "passkey"})
		return
	}

	parsedAssertion, err := protocol.ParseCredentialRequestResponseBytes(req.Credential)
	if err != nil {
		limiter.RecordFailure(ip)
		utils.FailWithData(c, "通行密钥响应格式无效", gin.H{"errorType": "passkey"})
		return
	}

	var (
		matchedUser *models.User
		matchedCred *webauthn.Credential
	)

	if strings.TrimSpace(challengeRecord.Username) != "" {
		user, loadErr := models.LoadUserForMFAChallenge(challengeRecord.Username)
		if loadErr != nil {
			limiter.RecordFailure(ip)
			utils.FailWithData(c, "通行密钥验证失败", gin.H{"errorType": "passkey"})
			return
		}
		waUser, _, buildErr := models.BuildPasskeyWebAuthnUser(user)
		if buildErr != nil || len(waUser.Credentials) == 0 {
			limiter.RecordFailure(ip)
			utils.FailWithData(c, "通行密钥验证失败", gin.H{"errorType": "passkey"})
			return
		}
		matchedCred, err = wa.ValidateLogin(waUser, *session, parsedAssertion)
		if err != nil {
			limiter.RecordFailure(ip)
			utils.Warn("通行密钥登录校验失败: %v", err)
			utils.FailWithData(c, "通行密钥验证失败，请重试", gin.H{"errorType": "passkey"})
			return
		}
		matchedUser = user
	} else {
		var discoveredUser webauthn.User
		discoveredUser, matchedCred, err = wa.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
			var user *models.User
			if len(userHandle) > 0 {
				if u, uErr := models.FindUserByPasskeyHandle(userHandle); uErr == nil {
					user = u
				}
			}
			if user == nil && len(rawID) > 0 {
				if pk, pkErr := models.FindUserPasskeyByCredentialID(rawID); pkErr == nil {
					user, _ = models.FindUserByID(pk.UserID)
				}
			}
			if user == nil {
				return nil, fmt.Errorf("未找到匹配的通行密钥用户")
			}
			waUser, _, buildErr := models.BuildPasskeyWebAuthnUser(user)
			if buildErr != nil {
				return nil, buildErr
			}
			return waUser, nil
		}, *session, parsedAssertion)
		if err != nil {
			limiter.RecordFailure(ip)
			utils.Warn("通行密钥无用户名登录校验失败: %v", err)
			utils.FailWithData(c, "通行密钥验证失败，请重试", gin.H{"errorType": "passkey"})
			return
		}
		waUser, ok := discoveredUser.(*models.PasskeyWebAuthnUser)
		if !ok || waUser.User == nil {
			limiter.RecordFailure(ip)
			utils.FailWithData(c, "通行密钥验证失败", gin.H{"errorType": "passkey"})
			return
		}
		matchedUser = waUser.User
	}

	if matchedCred == nil || matchedCred.Authenticator.CloneWarning {
		limiter.RecordFailure(ip)
		utils.Warn("检测到疑似克隆的通行密钥登录尝试: user=%s", matchedUser.Username)
		utils.FailWithData(c, "通行密钥安全校验未通过，请重新绑定该密钥", gin.H{"errorType": "passkey"})
		return
	}

	pkRecord, err := models.FindUserPasskeyByCredentialID(matchedCred.ID)
	if err != nil || pkRecord.UserID != matchedUser.ID {
		limiter.RecordFailure(ip)
		utils.FailWithData(c, "通行密钥记录无效或已被移除", gin.H{"errorType": "passkey"})
		return
	}

	if updateErr := models.UpdatePasskeyUsage(pkRecord.ID, matchedCred, time.Now()); updateErr != nil {
		utils.Warn("更新通行密钥使用记录失败: %v", updateErr)
	}

	limiter.ClearFailures(ip)
	respondPasskeyLoginSuccess(c, matchedUser, pkRecord.ID, ip)
}

// ListUserPasskeys 返回当前用户已绑定的 Passkey 列表与登录有效期配置
func ListUserPasskeys(c *gin.Context) {
	user, ok := requireCurrentUser(c)
	if !ok {
		return
	}
	passkeys, err := models.ListUserPasskeys(user.ID)
	if err != nil {
		utils.Error("查询用户通行密钥失败: %v", err)
		utils.FailWithMsg(c, "获取通行密钥列表失败")
		return
	}
	items := make([]passkeyItemResponse, 0, len(passkeys))
	for _, pk := range passkeys {
		items = append(items, toPasskeyItemResponse(pk))
	}
	utils.OkDetailed(c, "获取通行密钥列表成功", gin.H{
		"passkeys":       items,
		"sessionTtlDays": models.GetPasskeySessionTTLDays(),
		"maxPerUser":     models.PasskeyMaxPerUser,
	})
}

// BeginPasskeyRegistration 开始为当前用户注册新的 Passkey（需重新验证密码/TOTP）
func BeginPasskeyRegistration(c *gin.Context) {
	user, ok := requireCurrentUser(c)
	if !ok {
		return
	}
	var req beginPasskeyRegistrationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "请求参数错误: "+err.Error())
		return
	}
	if err := requireMFAReauth(user, req.Password, req.Code); err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	if models.CountUserPasskeys(user.ID) >= models.PasskeyMaxPerUser {
		utils.FailWithMsg(c, fmt.Sprintf("每个账户最多绑定 %d 个通行密钥", models.PasskeyMaxPerUser))
		return
	}

	wa, err := newWebAuthnForContext(c)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	waUser, _, err := models.BuildPasskeyWebAuthnUser(user)
	if err != nil {
		utils.Error("准备通行密钥注册用户信息失败: %v", err)
		utils.FailWithMsg(c, "准备通行密钥注册失败")
		return
	}

	excludeList := models.BuildExcludedCredentials(waUser.Credentials)
	creation, session, err := wa.BeginRegistration(
		waUser,
		webauthn.WithExclusions(excludeList),
		webauthn.WithConveyancePreference(protocol.PreferNoAttestation),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationPreferred,
		}),
	)
	if err != nil {
		utils.Error("生成通行密钥注册选项失败: %v", err)
		utils.FailWithMsg(c, "生成通行密钥注册选项失败")
		return
	}

	challengeID, err := savePasskeySession(user.Username, passkeyPurposeRegister, session)
	if err != nil {
		utils.Error("保存通行密钥注册挑战失败: %v", err)
		utils.FailWithMsg(c, "保存通行密钥注册会话失败")
		return
	}

	utils.OkDetailed(c, "通行密钥注册准备完成", gin.H{
		"challengeId": challengeID,
		"options":     creation,
	})
}

// FinishPasskeyRegistration 完成当前用户的 Passkey 注册并持久化凭证
func FinishPasskeyRegistration(c *gin.Context) {
	user, ok := requireCurrentUser(c)
	if !ok {
		return
	}
	var req finishPasskeyRegistrationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "请求参数错误: "+err.Error())
		return
	}

	challengeRecord, session, err := loadAndConsumePasskeySession(req.ChallengeID, passkeyPurposeRegister)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	if challengeRecord.Username != user.Username {
		utils.Forbidden(c, "注册会话与当前用户不匹配")
		return
	}

	wa, err := newWebAuthnForContext(c)
	if err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	waUser, userHandle, err := models.BuildPasskeyWebAuthnUser(user)
	if err != nil {
		utils.FailWithMsg(c, "读取通行密钥用户信息失败")
		return
	}

	parsedCreation, err := protocol.ParseCredentialCreationResponseBytes(req.Credential)
	if err != nil {
		utils.FailWithMsg(c, "通行密钥注册响应格式无效")
		return
	}

	cred, err := wa.CreateCredential(waUser, *session, parsedCreation)
	if err != nil {
		utils.Warn("验证通行密钥注册凭证失败: %v", err)
		utils.FailWithMsg(c, "验证通行密钥注册失败: "+err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("Passkey %s", time.Now().Format("2006-01-02 15:04"))
	}
	if len([]rune(name)) > models.PasskeyMaxNameLength {
		name = string([]rune(name)[:models.PasskeyMaxNameLength])
	}

	pk, err := models.CreateUserPasskey(user, userHandle, name, cred)
	if err != nil {
		utils.Error("保存通行密钥失败: %v", err)
		utils.FailWithMsg(c, "保存通行密钥失败")
		return
	}

	utils.OkDetailed(c, "通行密钥添加成功", gin.H{
		"passkey": toPasskeyItemResponse(*pk),
		"status":  buildMFAStatus(user),
	})
}

// RenameUserPasskey 重命名当前用户的指定通行密钥
func RenameUserPasskey(c *gin.Context) {
	user, ok := requireCurrentUser(c)
	if !ok {
		return
	}
	passkeyID, err := strconv.Atoi(c.Param("id"))
	if err != nil || passkeyID <= 0 {
		utils.FailWithMsg(c, "无效的通行密钥 ID")
		return
	}
	var req renamePasskeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "请求参数错误: "+err.Error())
		return
	}
	pk, err := models.RenameUserPasskey(user.ID, passkeyID, req.Name)
	if err != nil {
		if models.IsRecordNotFound(err) {
			utils.FailWithMsg(c, "通行密钥不存在")
			return
		}
		utils.FailWithMsg(c, err.Error())
		return
	}
	utils.OkDetailed(c, "通行密钥名称已更新", gin.H{
		"passkey": toPasskeyItemResponse(*pk),
	})
}

// DeleteUserPasskey 删除当前用户的指定通行密钥（需重新验证密码/TOTP，并即时吊销对应会话）
func DeleteUserPasskey(c *gin.Context) {
	user, ok := requireCurrentUser(c)
	if !ok {
		return
	}
	passkeyID, err := strconv.Atoi(c.Param("id"))
	if err != nil || passkeyID <= 0 {
		utils.FailWithMsg(c, "无效的通行密钥 ID")
		return
	}
	var req deletePasskeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "请求参数错误: "+err.Error())
		return
	}
	if err := requireMFAReauth(user, req.Password, req.Code); err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	if err := models.DeleteUserPasskey(user.ID, passkeyID); err != nil {
		if models.IsRecordNotFound(err) {
			utils.FailWithMsg(c, "通行密钥不存在")
			return
		}
		utils.Error("删除通行密钥失败: %v", err)
		utils.FailWithMsg(c, "删除通行密钥失败")
		return
	}
	utils.OkDetailed(c, "通行密钥已删除", gin.H{
		"status": buildMFAStatus(user),
	})
}

// UpdatePasskeySettings 更新 Passkey 登录有效期（0 表示永久有效，支持自定义天数）
func UpdatePasskeySettings(c *gin.Context) {
	user, ok := requireCurrentUser(c)
	if !ok {
		return
	}
	var req updatePasskeySettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithMsg(c, "请求参数错误: "+err.Error())
		return
	}
	if err := models.SetPasskeySessionTTLDays(req.SessionTTLDays); err != nil {
		utils.FailWithMsg(c, err.Error())
		return
	}
	utils.OkDetailed(c, "通行密钥登录有效期已更新", gin.H{
		"sessionTtlDays": models.GetPasskeySessionTTLDays(),
		"status":         buildMFAStatus(user),
	})
}
