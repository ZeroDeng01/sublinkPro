package sqldump

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"sublink/database"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// Materialize decodes the application backup into a temporary source
// for the existing cross-database importer. SQL from the archive is never
// executed. The only writes are bound INSERTs into model-defined tables.
func Materialize(ctx context.Context, dumpPath, sourcePath, dialect string, tables []any) error {
	file, err := os.Open(dumpPath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), maxDumpRowBytes)
	firstLine, version, err := dataBlockStart(ctx, scanner, dialect)
	if err != nil {
		return err
	}

	dest, err := database.OpenMigrationSourceSQLite(sourcePath)
	if err != nil {
		return err
	}
	db, err := dest.DB()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := dest.WithContext(ctx).AutoMigrate(tables...); err != nil {
		return err
	}

	schemas := make(map[string]*schema.Schema, len(tables))
	sequenceStatements := make(map[string]bool)
	for _, model := range tables {
		stmt := &gorm.Statement{DB: dest}
		if err := stmt.Parse(model); err != nil {
			return err
		}
		schemas[dumpIdentifier(stmt.Schema.Table, dialect)] = stmt.Schema
		if reset := dumpSequenceReset(stmt.Schema, dialect); reset != "" {
			sequenceStatements[reset] = true
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var lastPrefix string
	var fields []*schema.Field
	var insert *sql.Stmt
	defer func() {
		if insert != nil {
			_ = insert.Close()
		}
	}()
	for line := firstLine; scanner.Scan(); line++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		row := scanner.Text()
		if sequenceStatements[row] {
			continue
		}
		if (version == 1 && row == "COMMIT;") || (version == nativeMySQLVersion && row == dumpEnd) {
			if scanner.Scan() || scanner.Err() != nil {
				return fmt.Errorf("SQL 备份提交后存在额外内容")
			}
			return tx.Commit()
		}
		if version == 2 && row == dataEnd {
			if err := finishDataBlock(ctx, scanner); err != nil {
				return err
			}
			return tx.Commit()
		}
		if version == nativeMySQLVersion && !strings.HasPrefix(row, "INSERT INTO ") {
			continue
		}
		prefix, values, ok := strings.Cut(row, ") VALUES (")
		values, ended := strings.CutSuffix(values, ");")
		if !ok || !ended {
			return fmt.Errorf("SQL 备份第 %d 行格式无效", line)
		}
		if prefix != lastPrefix {
			if insert != nil {
				_ = insert.Close()
			}
			query, newFields, err := snapshotInsert(dest, schemas, prefix, dialect, version == nativeMySQLVersion)
			if err != nil {
				return fmt.Errorf("SQL 备份第 %d 行: %w", line, err)
			}
			insert, err = tx.PrepareContext(ctx, query)
			if err != nil {
				return err
			}
			fields, lastPrefix = newFields, prefix
		}
		var params []any
		if version == nativeMySQLVersion {
			params, err = decodeNativeMySQLRow(values, fields)
		} else {
			params, err = decodeDumpRow(values, fields, dialect)
		}
		if err != nil {
			return fmt.Errorf("SQL 备份第 %d 行: %w", line, err)
		}
		if _, err := insert.ExecContext(ctx, params...); err != nil {
			return fmt.Errorf("导入 SQL 备份第 %d 行失败: %w", line, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return fmt.Errorf("SQL 备份缺少结束语句")
}

// Only the data block is decoded. Schema and session statements are for
// manual restoration and are ignored by SublinkPro.
func dataBlockStart(ctx context.Context, scanner *bufio.Scanner, dialect string) (line, version int, err error) {
	if scanner.Scan() {
		switch scanner.Text() {
		case dumpHeader(database.DialectMySQL, nativeMySQLVersion):
			if dialect == database.DialectMySQL {
				return 2, nativeMySQLVersion, nil
			}
		case dumpHeader(dialect, 1):
			if scanner.Scan() && scanner.Text() == "BEGIN;" {
				return 3, 1, nil
			}
		case dumpHeader(dialect, 2):
			for line := 2; scanner.Scan(); line++ {
				if err := ctx.Err(); err != nil {
					return 0, 0, err
				}
				if scanner.Text() == dataStart {
					return line + 1, 2, nil
				}
			}
		}
	}
	return 0, 0, fmt.Errorf("不支持的 SublinkPro SQL 备份格式")
}

func finishDataBlock(ctx context.Context, scanner *bufio.Scanner) error {
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if scanner.Text() == dumpEnd {
			if scanner.Scan() || scanner.Err() != nil {
				return fmt.Errorf("SQL 备份结束后存在额外内容")
			}
			return nil
		}
	}
	return fmt.Errorf("SQL 备份缺少结束标记")
}

func snapshotInsert(dest *gorm.DB, tables map[string]*schema.Schema, prefix, dialect string, nativeMySQL bool) (string, []*schema.Field, error) {
	body, ok := strings.CutPrefix(prefix, "INSERT INTO ")
	name, columns, hasColumns := strings.Cut(body, " (")
	table := tables[name]
	if !ok || !hasColumns || table == nil {
		return "", nil, fmt.Errorf("只支持导入应用数据表")
	}
	stmt := &gorm.Statement{DB: dest}
	seen := make(map[string]bool)
	var fields []*schema.Field
	var identifiers []string
	for columns != "" {
		var quoted string
		if nativeMySQL {
			var err error
			quoted, columns, err = nextMySQLToken(columns, '`')
			if err != nil {
				return "", nil, err
			}
		} else {
			quoted, columns, _ = strings.Cut(columns, ", ")
		}
		if len(quoted) < 3 {
			return "", nil, fmt.Errorf("SQL 备份字段无效")
		}
		name := quoted[1 : len(quoted)-1]
		if nativeMySQL {
			name = strings.ReplaceAll(name, "``", "`")
		}
		field := table.FieldsByDBName[name]
		if (!nativeMySQL && field == nil) || seen[name] || quoted != dumpIdentifier(name, dialect) {
			return "", nil, fmt.Errorf("SQL 备份字段无效或重复")
		}
		seen[name] = true
		fields = append(fields, field)
		if field != nil {
			identifiers = append(identifiers, stmt.Quote(field.DBName))
		}
	}
	if len(identifiers) == 0 {
		return "", nil, fmt.Errorf("SQL 备份未包含可导入的字段")
	}
	query := "INSERT INTO " + stmt.Quote(table.Table) + " (" + strings.Join(identifiers, ", ") + ") VALUES (" +
		strings.Repeat("?, ", len(identifiers)-1) + "?)"
	return query, fields, nil
}

func decodeDumpRow(row string, fields []*schema.Field, dialect string) ([]any, error) {
	params := make([]any, 0, len(fields))
	for token := range strings.SplitSeq(row, ", ") {
		if len(params) == len(fields) {
			return nil, fmt.Errorf("SQL 备份字段数量不符")
		}
		field := fields[len(params)]
		value, err := decodeDumpLiteral(token, field, dialect)
		if err != nil {
			return nil, fmt.Errorf("字段 %s 的备份值无效", field.DBName)
		}
		params = append(params, value)
	}
	if len(params) != len(fields) {
		return nil, fmt.Errorf("SQL 备份字段数量不符")
	}
	return params, nil
}

func decodeDumpLiteral(token string, field *schema.Field, dialect string) (any, error) {
	switch token {
	case "NULL":
		return nil, nil
	case "TRUE":
		return true, nil
	case "FALSE":
		return false, nil
	}
	prefix, suffix := dumpHexParts(field.DataType == schema.Bytes, dialect)
	if value, ok := strings.CutPrefix(token, prefix); ok {
		if value, ok := strings.CutSuffix(value, suffix); ok {
			decoded, err := hex.DecodeString(value)
			if field.DataType == schema.Bytes {
				return decoded, err
			}
			return string(decoded), err
		}
	}
	if body, ok := strings.CutPrefix(token, "'"); ok {
		if body, ok := strings.CutSuffix(body, "'"); ok {
			if field.DataType == schema.Time {
				return time.Parse(dumpTimeLayout(dialect), body)
			}
			if field.DataType == schema.Float {
				return strconv.ParseFloat(body, 64)
			}
		}
	}
	if v, err := strconv.ParseInt(token, 10, 64); err == nil {
		return v, nil
	}
	return strconv.ParseFloat(token, 64)
}
