package database

import (
	"net/url"
	"strings"
	"testing"
)

func TestPostgresSchemaVersionCompatibility(t *testing.T) {
	const before = "SET lock_timeout = 0;\n"
	const timeout = "SET transaction_timeout = 0;\n"
	const after = "SET client_encoding = 'UTF8';\nCOMMENT ON TABLE items IS 'first\n" + timeout + "last';\n"
	for _, tc := range []struct {
		version     int
		input, want string
	}{
		{160000, before + timeout + after, before + after},
		{160000, before + after, before + after},
		{170000, before + timeout + after, before + timeout + after},
	} {
		var got strings.Builder
		if err := copyPostgresSchema(&got, strings.NewReader(tc.input), tc.version); err != nil {
			t.Fatal(err)
		}
		if got.String() != tc.want {
			t.Fatalf("server version %d: unexpected schema %q", tc.version, got.String())
		}
	}
}

func TestPostgresDumpConnectionKeepsCredentialsOutOfArguments(t *testing.T) {
	t.Setenv("PGPASSWORD", "environment-password")
	dsn, password, err := postgresDumpConnection("postgresql://backup:url-password@db.example:5544/app?password=query-password&sslmode=verify-full&search_path=custom")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, set := parsed.User.Password(); set || parsed.Query().Has("password") || password != "query-password" {
		t.Fatal("password was not isolated from the connection argument")
	}
	if parsed.Host != "db.example:5544" || parsed.Path != "/app" || parsed.User.Username() != "backup" ||
		parsed.Query().Get("sslmode") != "verify-full" || parsed.Query().Has("search_path") {
		t.Fatal("connection options were not mapped to libpq")
	}
	_, password, err = postgresDumpConnection("postgresql://backup@db.example/app")
	if err != nil || password != "environment-password" {
		t.Fatalf("expected libpq environment password, got error %v", err)
	}
}
