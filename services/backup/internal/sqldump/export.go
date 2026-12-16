package sqldump

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"sublink/database"

	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// Limit a single row on both export and import. The archive has a separate
// overall size limit, and the number of rows does not affect memory usage.
const maxDumpRowBytes = 64 << 20

// Filenames are also used to identify the engine when restoring an archive.
const (
	MySQLFile    = "mysql.sql"
	PostgresFile = "postgresql.sql"

	dataStart = "-- SublinkPro application data begin"
	dataEnd   = "-- SublinkPro application data end"
	dumpEnd   = "-- SublinkPro backup end"
)

func dumpHeader(dialect string, version int) string {
	return fmt.Sprintf("-- SublinkPro data backup v%d %s", version, dialect)
}

type dumpTable struct {
	model  any
	schema *schema.Schema
}

// Write produces a schema-and-data SQL backup for the supplied application tables.
func Write(ctx context.Context, dst io.Writer, db *gorm.DB, dialect string, tableModels []any) error {
	if len(tableModels) == 0 {
		return fmt.Errorf("SQL 备份表清单为空")
	}
	tables := make([]dumpTable, 0, len(tableModels))
	for _, model := range tableModels {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			return err
		}
		tables = append(tables, dumpTable{model: model, schema: stmt.Schema})
	}
	if dialect == database.DialectMySQL {
		return writeNativeMySQLDump(ctx, dst, db, tables)
	}
	if dialect != database.DialectPostgres {
		return fmt.Errorf("不支持的 SQL 备份数据库类型")
	}
	writer := bufio.NewWriter(dst)
	if _, err := fmt.Fprintln(writer, dumpHeader(dialect, 2)); err != nil {
		return err
	}
	err := db.WithContext(ctx).Transaction(func(source *gorm.DB) error {
		finish, err := writePostgresSchema(ctx, writer, source, tables)
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintln(writer, dataStart); err != nil {
			return err
		}
		for _, table := range tables {
			if err := exportPostgresTable(writer, source, table); err != nil {
				return fmt.Errorf("导出表 %s 失败: %w", table.schema.Table, err)
			}
		}
		if _, err = fmt.Fprintln(writer, dataEnd); err != nil {
			return err
		}
		return finish()
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, dumpEnd); err != nil {
		return err
	}
	return writer.Flush()
}

func writeNativeMySQLDump(ctx context.Context, dst io.Writer, db *gorm.DB, tables []dumpTable) error {
	names := make([]string, 0, len(tables))
	for _, table := range tables {
		names = append(names, table.schema.Table)
	}
	if _, err := fmt.Fprintln(dst, dumpHeader(database.DialectMySQL, nativeMySQLVersion)); err != nil {
		return err
	}
	if err := database.WriteMySQLDump(ctx, &dumpLineLimit{dst: dst}, db, names); err != nil {
		return err
	}
	_, err := fmt.Fprintln(dst, "\n"+dumpEnd)
	return err
}

// Keep native output within the line limit enforced by the restore scanner.
type dumpLineLimit struct {
	dst  io.Writer
	size int
}

func (limit *dumpLineLimit) Write(data []byte) (int, error) {
	for chunk := data; len(chunk) > 0; {
		end := bytes.IndexByte(chunk, '\n')
		if end < 0 {
			limit.size += len(chunk)
			if limit.size >= maxDumpRowBytes {
				return 0, fmt.Errorf("SQL 备份记录超过 %d 字节", maxDumpRowBytes)
			}
			break
		}
		if limit.size+end >= maxDumpRowBytes {
			return 0, fmt.Errorf("SQL 备份记录超过 %d 字节", maxDumpRowBytes)
		}
		limit.size = 0
		chunk = chunk[end+1:]
	}
	return limit.dst.Write(data)
}

func dumpIdentifier(name, dialect string) string {
	quote := "\""
	if dialect == database.DialectMySQL {
		quote = "`"
	}
	return quote + strings.ReplaceAll(name, quote, quote+quote) + quote
}

func exportPostgresTable(writer io.Writer, source *gorm.DB, t dumpTable) error {
	const dialect = database.DialectPostgres
	table := t.schema
	columns := table.DBNames
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = dumpIdentifier(column, dialect)
	}
	prefix := "INSERT INTO " + dumpIdentifier(table.Table, dialect) + " (" + strings.Join(quoted, ", ") + ") VALUES ("
	rows, err := source.Unscoped().Model(t.model).Select(columns).Rows()
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	values := make([]any, len(columns))
	pointers := make([]any, len(columns))
	tokens := make([]string, len(columns))
	for i := range values {
		pointers[i] = &values[i]
	}
	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return err
		}
		size := len(prefix) + len(values)*2
		for i, value := range values {
			literal, err := dumpPostgresLiteral(value, table.FieldsByDBName[columns[i]])
			if err != nil {
				return fmt.Errorf("字段 %s: %w", columns[i], err)
			}
			size += len(literal)
			if size >= maxDumpRowBytes {
				return fmt.Errorf("SQL 备份记录超过 %d 字节", maxDumpRowBytes)
			}
			tokens[i] = literal
		}
		if _, err := io.WriteString(writer, prefix+strings.Join(tokens, ", ")+");\n"); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if reset := dumpSequenceReset(table, dialect); reset != "" {
		_, err := fmt.Fprintln(writer, reset)
		return err
	}
	return nil
}

// PostgreSQL sequences do not automatically advance when IDs are imported.
func dumpSequenceReset(table *schema.Schema, dialect string) string {
	id := table.PrioritizedPrimaryField
	if dialect != database.DialectPostgres || id == nil || !id.AutoIncrement {
		return ""
	}
	name := dumpIdentifier(table.Table, dialect)
	column := dumpIdentifier(id.DBName, dialect)
	return fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s', '%s'), max(%s), true) FROM %s HAVING max(%s) > 0;",
		strings.ReplaceAll(name, "'", "''"), strings.ReplaceAll(id.DBName, "'", "''"), column, name, column)
}

// Encode text and binary as hex so an exported row always occupies one line,
// independently of server quote and backslash settings.
func dumpPostgresLiteral(value any, field *schema.Field) (string, error) {
	switch v := value.(type) {
	case nil:
		return "NULL", nil
	case bool:
		if v {
			return "TRUE", nil
		}
		return "FALSE", nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case uint64:
		return strconv.FormatUint(v, 10), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "'" + strconv.FormatFloat(v, 'g', -1, 64) + "'", nil
		}
		return strconv.FormatFloat(v, 'g', -1, 64), nil
	case time.Time:
		return "'" + v.Format(time.RFC3339Nano) + "'", nil
	case []byte:
		return dumpHex(v, field.DataType == schema.Bytes, database.DialectPostgres), nil
	case string:
		return dumpHex([]byte(v), field.DataType == schema.Bytes, database.DialectPostgres), nil
	default:
		return "", fmt.Errorf("不支持的数据库值类型 %T", value)
	}
}

func dumpTimeLayout(dialect string) string {
	if dialect == database.DialectMySQL {
		return "2006-01-02 15:04:05.999999"
	}
	return time.RFC3339Nano
}

func dumpHexParts(binary bool, dialect string) (string, string) {
	if dialect == database.DialectMySQL {
		if binary {
			return "X'", "'"
		}
		return "CONVERT(X'", "' USING utf8mb4)"
	}
	if binary {
		return "decode('", "','hex')"
	}
	return "convert_from(decode('", "','hex'),'UTF8')"
}

func dumpHex(value []byte, binary bool, dialect string) string {
	prefix, suffix := dumpHexParts(binary, dialect)
	return prefix + hex.EncodeToString(value) + suffix
}
