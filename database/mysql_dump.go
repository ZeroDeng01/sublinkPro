package database

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	mysqlcfg "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// WriteMySQLDump streams the selected application's tables from one native dump.
func WriteMySQLDump(ctx context.Context, dst io.Writer, db *gorm.DB, tables []string) error {
	dialector, ok := db.Dialector.(*mysql.Dialector)
	if !ok || len(tables) == 0 {
		return fmt.Errorf("无法读取 MySQL 备份连接配置或表清单")
	}
	cfg, err := mysqlcfg.ParseDSN(dialector.DSN)
	if err != nil {
		return fmt.Errorf("MySQL 备份连接配置无效")
	}
	binary, err := exec.LookPath("mysqldump")
	if err != nil {
		binary, err = exec.LookPath("mariadb-dump")
		if err != nil {
			return fmt.Errorf("找不到 mysqldump 或 mariadb-dump，请安装兼容的 MySQL 客户端")
		}
	}
	help, err := exec.CommandContext(ctx, binary, "--no-defaults", "--help").Output()
	if err != nil {
		return fmt.Errorf("读取 MySQL 备份客户端选项失败: %w", err)
	}
	supported := string(help)
	mysqlClient := strings.Contains(supported, "--set-gtid-purged")
	options, err := mysqlDumpOptions(cfg, mysqlClient)
	if err != nil {
		return err
	}
	directory, err := os.MkdirTemp("", "sublink-mysql-client-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(directory) }()
	optionsPath := filepath.Join(directory, "client.cnf")
	if err := os.WriteFile(optionsPath, []byte(options), 0o600); err != nil {
		return err
	}
	args := []string{
		"--defaults-file=" + optionsPath, "--single-transaction", "--quick",
		"--complete-insert", "--skip-extended-insert", "--hex-blob", "--quote-names",
		"--no-tablespaces", "--skip-add-drop-table", "--skip-add-locks",
		"--skip-disable-keys", "--skip-lock-tables", "--skip-triggers",
		"--default-character-set=utf8mb4", "--max-allowed-packet=1G",
	}
	if mysqlClient {
		args = append(args, "--set-gtid-purged=OFF")
	}
	if strings.Contains(supported, "--column-statistics") {
		args = append(args, "--column-statistics=0")
	}
	if mysqlClient && strings.Contains(supported, "--get-server-public-key") && (cfg.TLSConfig == "" || cfg.TLSConfig == "false" || cfg.TLSConfig == "preferred") {
		args = append(args, "--get-server-public-key")
	}
	args = append(args, "--", cfg.DBName)
	args = append(args, tables...)

	cmd := exec.CommandContext(ctx, binary, args...)
	// Oracle clients may read login paths even with an explicit defaults file.
	cmd.Env = append(os.Environ(), "MYSQL_TEST_LOGIN_FILE="+filepath.Join(directory, "login.cnf"))
	cmd.Stdout = dst
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("MySQL 客户端导出失败: %w", err)
	}
	return nil
}

func mysqlDumpOptions(cfg *mysqlcfg.Config, mysqlClient bool) (string, error) {
	var options strings.Builder
	options.WriteString("[client]\n")
	writeMySQLOption(&options, "user", cfg.User)
	writeMySQLOption(&options, "password", cfg.Passwd)

	switch cfg.Net {
	case "tcp", "tcp4", "tcp6":
		host, port, err := net.SplitHostPort(cfg.Addr)
		if err != nil {
			return "", fmt.Errorf("MySQL 备份连接地址无效")
		}
		writeMySQLOption(&options, "protocol", "TCP")
		writeMySQLOption(&options, "host", host)
		writeMySQLOption(&options, "port", port)
	case "unix":
		writeMySQLOption(&options, "protocol", "SOCKET")
		writeMySQLOption(&options, "socket", cfg.Addr)
	default:
		return "", fmt.Errorf("MySQL 备份客户端不支持该连接协议")
	}

	var mode string
	switch cfg.TLSConfig {
	case "", "false":
		mode = "DISABLED"
	case "preferred":
		mode = "PREFERRED"
	case "skip-verify":
		mode = "REQUIRED"
	case "true":
		mode = "VERIFY_IDENTITY"
	default:
		return "", fmt.Errorf("MySQL 备份客户端无法继承应用的自定义 TLS 配置")
	}
	if mysqlClient {
		writeMySQLOption(&options, "ssl-mode", mode)
	} else if mode == "DISABLED" {
		options.WriteString("skip-ssl\n")
	} else {
		options.WriteString("ssl\n")
		if mode == "VERIFY_IDENTITY" {
			options.WriteString("ssl-verify-server-cert\n")
		} else {
			options.WriteString("skip-ssl-verify-server-cert\n")
		}
	}
	return options.String(), nil
}

var mysqlOptionEscaper = strings.NewReplacer(
	`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`,
)

func writeMySQLOption(writer *strings.Builder, name, value string) {
	fmt.Fprintf(writer, "%s=\"%s\"\n", name, mysqlOptionEscaper.Replace(value))
}
