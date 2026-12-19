package mcp

import (
	"errors"
	"testing"
)

func TestNormalizeMCPOrigin(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
		err   error
	}{
		{input: "http://localhost:3000", want: "http://localhost:3000"},
		{input: "http://LOCALHOST:80/", want: "http://localhost"},
		{input: "http://127.0.0.2", want: "http://127.0.0.2"},
		{input: "http://10.20.0.7:8000", want: "http://10.20.0.7:8000"},
		{input: "http://172.31.0.5", want: "http://172.31.0.5"},
		{input: "http://192.168.1.20:8000", want: "http://192.168.1.20:8000"},
		{input: "http://[0:0:0:0:0:0:0:1]:3000", want: "http://[::1]:3000"},
		{input: "http://[fd00::1]:3000", want: "http://[fd00::1]:3000"},
		{input: "http://[::ffff:192.168.1.20]", want: "http://[::ffff:192.168.1.20]"},
		{input: "https://Example.Test:443/", want: "https://example.test"},
		{input: "https://example.test:8443", want: "https://example.test:8443"},
		{input: "http://example.test", err: ErrHTTPSRequired},
		{input: "http://server.local", err: ErrHTTPSRequired},
		{input: "http://localhost.example.test", err: ErrHTTPSRequired},
		{input: "http://8.8.8.8", err: ErrHTTPSRequired},
		{input: "http://[2001:4860::1]", err: ErrHTTPSRequired},
		{input: "http://[::ffff:8.8.8.8]", err: ErrHTTPSRequired},
		{input: "http://0.0.0.0", err: ErrHTTPSRequired},
		{input: "http://[::]", err: ErrHTTPSRequired},
		{input: "http://100.64.0.1", err: ErrHTTPSRequired},
		{input: "http://169.254.1.1", err: ErrHTTPSRequired},
		{input: "http://localhost:0", err: ErrInvalidOrigin},
		{input: "http://localhost:65536", err: ErrInvalidOrigin},
		{input: "http://localhost/api/mcp", err: ErrInvalidOrigin},
		{input: "http://localhost?query=1", err: ErrInvalidOrigin},
		{input: "http://localhost#fragment", err: ErrInvalidOrigin},
		{input: "http://login`localhost", err: ErrInvalidOrigin},
		{input: "ftp://localhost", err: ErrInvalidOrigin},
		{input: "", err: ErrInvalidOrigin},
	} {
		t.Run(test.input, func(t *testing.T) {
			got, err := normalizeOrigin(test.input)
			if got != test.want || !errors.Is(err, test.err) {
				t.Fatalf("normalizeOrigin(%q) = %q, %v; want %q, %v", test.input, got, err, test.want, test.err)
			}
		})
	}
}
