package mcp

import (
	_ "embed"
	"encoding/csv"
	"strings"
)

//go:embed coverage.tsv
var routeCoverage string

type CoverageEntry struct {
	Method    string
	Path      string
	Operation string
	Owner     string
	Status    string
	Target    string
	Scope     string
	Test      string
}

// Coverage records the disposition of the Web API at the MCP integration boundary.
func Coverage() ([]CoverageEntry, error) {
	reader := csv.NewReader(strings.NewReader(routeCoverage))
	reader.Comma = '\t'
	reader.Comment = '#'
	reader.FieldsPerRecord = 8
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	entries := make([]CoverageEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, CoverageEntry{
			Method: row[0], Path: row[1], Operation: row[2], Owner: row[3],
			Status: row[4], Target: row[5], Scope: row[6], Test: row[7],
		})
	}
	return entries, nil
}
