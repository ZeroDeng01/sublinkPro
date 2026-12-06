package cloudflared

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestUnexpectedExitPreservesDiagnosticAndSchedulesRetry(t *testing.T) {
	const token = "test-connector-token"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestCloudflaredChild$")
	cmd.Env = append(os.Environ(), "SUBLINK_TEST_CLOUDFLARED_CHILD=1", "SUBLINK_TEST_CLOUDFLARED_TOKEN="+token)

	manager := &Manager{}
	t.Cleanup(func() { _ = manager.Shutdown() })
	manager.mu.Lock()
	err = manager.startCommandLocked(cmd, cancel, token, time.Minute)
	done := manager.done
	manager.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("connector did not finish")
	}

	manager.mu.Lock()
	running, retrying, diagnostic := manager.cmd != nil, manager.retryTimer != nil, manager.lastError
	manager.mu.Unlock()
	if running || !retrying {
		t.Fatalf("running = %t, retrying = %t, want false, true", running, retrying)
	}
	if want := "2026-12-04T00:00:00Z ERR edge discovery failed (token [REDACTED])"; diagnostic != want {
		t.Fatalf("last diagnostic = %q, want %q", diagnostic, want)
	}

	if err := manager.Shutdown(); err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	retrying = manager.retryTimer != nil
	manager.mu.Unlock()
	if retrying {
		t.Fatal("shutdown left a retry pending")
	}
}

func TestCloudflaredChild(t *testing.T) {
	if os.Getenv("SUBLINK_TEST_CLOUDFLARED_CHILD") != "1" {
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "2026-12-04T00:00:00Z ERR edge discovery failed (token %s)\n2026-12-04T00:00:01Z INF Tunnel server stopped", os.Getenv("SUBLINK_TEST_CLOUDFLARED_TOKEN"))
	os.Exit(1)
}

func TestNormalizeToken(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "plain token", input: "  abc.def.ghi  ", want: "abc.def.ghi"},
		{name: "service install command", input: "cloudflared service install eyJhIjoiabc", want: "eyJhIjoiabc"},
		{name: "windows service install command", input: "cloudflared.exe service install eyJhIjoiabc", want: "eyJhIjoiabc"},
		{
			name:  "multiple pasted install commands",
			input: "sudo cloudflared service install eyJhIjoiold brew install cloudflared && sudo cloudflared service install eyJhIjoinew cloudflared.exe service install eyJhIjoifinal",
			want:  "eyJhIjoifinal",
		},
		{name: "empty", input: "   ", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := normalizeToken(tt.input); got != tt.want {
				t.Fatalf("normalizeToken() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTruncateMessage(t *testing.T) {
	short := "cloudflared started"
	if got := truncateMessage(short); got != short {
		t.Fatalf("truncateMessage(short) = %q, want %q", got, short)
	}

	long := make([]byte, maxMessageLength+20)
	for i := range long {
		long[i] = 'a'
	}
	got := truncateMessage(string(long))
	if len(got) != maxMessageLength+3 {
		t.Fatalf("truncateMessage(long) length = %d, want %d", len(got), maxMessageLength+3)
	}
}

func TestRedactAssignment(t *testing.T) {
	input := "failed with TUNNEL_TOKEN=secret-token"
	got := redactAssignment(input, "TUNNEL_TOKEN=")
	want := "failed with TUNNEL_TOKEN=[REDACTED]"
	if got != want {
		t.Fatalf("redacted message = %q, want %q", got, want)
	}
}

func TestParseVersionOutput(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{name: "standard output", output: "cloudflared version 2026.5.0 (built 2026-05-01)\n", want: "2026.5.0"},
		{name: "full version line fallback", output: "cloudflared dev-build\nextra", want: "cloudflared dev-build"},
		{name: "empty", output: "  ", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseVersionOutput(tt.output); got != tt.want {
				t.Fatalf("parseVersionOutput() = %q, want %q", got, tt.want)
			}
		})
	}
}
