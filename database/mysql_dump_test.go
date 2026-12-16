package database

import (
	"strings"
	"testing"

	mysqlcfg "github.com/go-sql-driver/mysql"
)

func TestMySQLDumpOptions(t *testing.T) {
	cfg := &mysqlcfg.Config{
		User:      "backup",
		Passwd:    "quotes\"\\\n[other]",
		Net:       "tcp",
		Addr:      "[::1]:3307",
		TLSConfig: "true",
	}
	for _, native := range []bool{true, false} {
		options, err := mysqlDumpOptions(cfg, native)
		if err != nil {
			t.Fatal(err)
		}
		expected := []string{`password="quotes\"\\\n[other]"`, `protocol="TCP"`, `host="::1"`, `port="3307"`}
		if native {
			expected = append(expected, `ssl-mode="VERIFY_IDENTITY"`)
		} else {
			expected = append(expected, "\nssl-verify-server-cert\n")
		}
		for _, value := range expected {
			if !strings.Contains(options, value) {
				t.Fatalf("missing expected option %q", value)
			}
		}
		if strings.Count(options, "\n[other]") != 0 {
			t.Fatal("password escaped the option value")
		}
	}
}
