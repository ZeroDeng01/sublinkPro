package sqldump

import (
	"context"
	"database/sql"
	"fmt"
	"io"

	"sublink/database"

	"gorm.io/gorm"
)

func writePostgresSchema(ctx context.Context, writer io.Writer, source *gorm.DB, tables []dumpTable) (func() error, error) {
	var snapshot database.PostgresSnapshot
	var schemaName sql.NullString
	if err := source.Raw("SELECT pg_export_snapshot(), current_schema(), current_setting('server_version_num')::int").
		Row().Scan(&snapshot.ID, &schemaName, &snapshot.ServerVersion); err != nil {
		return nil, err
	}
	if !schemaName.Valid {
		return nil, fmt.Errorf("PostgreSQL 连接没有可用的 schema")
	}
	schema := dumpIdentifier(schemaName.String, database.DialectPostgres)
	snapshot.Tables = make([]string, 0, len(tables))
	for _, table := range tables {
		snapshot.Tables = append(snapshot.Tables, schema+"."+dumpIdentifier(table.schema.Table, database.DialectPostgres))
	}
	if _, err := fmt.Fprintf(writer, "BEGIN;\nCREATE SCHEMA IF NOT EXISTS %s;\n", schema); err != nil {
		return nil, err
	}
	if err := snapshot.WriteSchema(ctx, writer, source, "pre-data"); err != nil {
		return nil, err
	}
	// pg_dump clears search_path. Select the same schema before emitting the rows.
	if _, err := fmt.Fprintf(writer, "\nSET LOCAL search_path TO %s;\n", schema); err != nil {
		return nil, err
	}
	return func() error {
		if err := snapshot.WriteSchema(ctx, writer, source, "post-data"); err != nil {
			return err
		}
		_, err := io.WriteString(writer, "\nCOMMIT;\n")
		return err
	}, nil
}
