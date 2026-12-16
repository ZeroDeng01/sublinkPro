package database

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// PostgresSnapshot describes the shared source for both pg_dump sections.
type PostgresSnapshot struct {
	ID            string
	ServerVersion int
	Tables        []string
}

// WriteSchema writes one pg_dump section from the data export transaction.
func (snapshot PostgresSnapshot) WriteSchema(ctx context.Context, w io.Writer, db *gorm.DB, section string) error {
	dialector, ok := db.Dialector.(*postgres.Dialector)
	if !ok {
		return fmt.Errorf("无法读取 PostgreSQL 连接配置")
	}
	dsn, password, err := postgresDumpConnection(dialector.DSN)
	if err != nil {
		return err
	}
	binary, err := exec.LookPath("pg_dump")
	if err != nil {
		return fmt.Errorf("找不到 pg_dump，请安装与 PostgreSQL 服务端版本兼容的客户端")
	}
	if section != "pre-data" && section != "post-data" {
		return fmt.Errorf("PostgreSQL 表结构备份分段无效")
	}
	args := []string{
		"--dbname=" + dsn, "--no-password", "--schema-only", "--section=" + section,
		"--snapshot=" + snapshot.ID, "--no-owner", "--no-privileges", "--strict-names",
	}
	for _, table := range snapshot.Tables {
		args = append(args, "--table="+table)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	copyErr := copyPostgresSchema(w, out, snapshot.ServerVersion)
	_ = out.Close()
	err = cmd.Wait()
	if copyErr != nil {
		return copyErr
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Avoid copying utility diagnostics containing connection details into
		// application logs, API responses or task history.
		return fmt.Errorf("pg_dump 导出 PostgreSQL 表结构失败 (%s)：%w", section, err)
	}
	return nil
}

func copyPostgresSchema(dst io.Writer, src io.Reader, serverVersion int) error {
	// Newer pg_dump clients emit this SET even for pre-17 servers, where
	// it aborts the restore transaction. Only inspect the session prologue.
	if serverVersion < 170000 {
		reader := bufio.NewReader(src)
		for {
			line, err := reader.ReadString('\n')
			if err != nil && err != io.EOF {
				return err
			}
			if strings.TrimSpace(line) == "SET transaction_timeout = 0;" {
				break
			}
			if _, writeErr := io.WriteString(dst, line); writeErr != nil {
				return writeErr
			}
			if err == io.EOF || strings.HasPrefix(line, "SET client_encoding") {
				break
			}
		}
		src = reader
	}
	_, err := io.Copy(dst, src)
	return err
}

func postgresDumpConnection(dsn string) (string, string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", "", fmt.Errorf("PostgreSQL 连接地址无效")
	}

	// libpq supports these connection options. pgx-only and session options
	// (such as search_path) do not need to be forwarded to pg_dump.
	options := parsed.Query()
	clientOptions := make(url.Values)
	for _, key := range []string{
		"host", "hostaddr", "port", "dbname", "user", "passfile", "sslmode",
		"sslcert", "sslkey", "sslrootcert", "sslcrl", "sslcrldir", "connect_timeout",
		"target_session_attrs", "application_name", "channel_binding",
	} {
		if values := options[key]; len(values) > 0 {
			clientOptions[key] = values
		}
	}
	password := os.Getenv("PGPASSWORD")
	if parsed.User != nil {
		if value, set := parsed.User.Password(); set {
			password = value
		}
		parsed.User = url.User(parsed.User.Username())
	}
	if options.Has("password") {
		password = options.Get("password")
	}
	parsed.RawQuery = clientOptions.Encode()
	return parsed.String(), password, nil
}
