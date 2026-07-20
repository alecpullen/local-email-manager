package signal

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSendSuccess(t *testing.T) {
	server, client := setupMockServer(t, `{"type":"send_success"}`)
	defer server.Close()

	ctx := context.Background()
	if err := client.Send(ctx, "+123", "hello"); err != nil {
		t.Fatalf("Send failed: %v", err)
	}
}

func TestSendFailure(t *testing.T) {
	logDir := t.TempDir()
	server, client := setupMockServer(t, `{"type":"send_error","error":"blocked"}`, WithLogDir(logDir))
	defer server.Close()

	ctx := context.Background()
	if err := client.Send(ctx, "+123", "hello"); err == nil {
		t.Fatal("expected error")
	}

	// Verify fallback log was written
	path := filepath.Join(logDir, "failed_alerts.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fallback log missing: %v", err)
	}
	if !strings.Contains(string(data), "hello") {
		t.Fatalf("fallback log missing message: %s", string(data))
	}
}

func TestSendSocketError(t *testing.T) {
	logDir := t.TempDir()
	// Use a non-existent socket path
	client := NewClient("/nonexistent/signal.sock", WithLogDir(logDir))

	ctx := context.Background()
	if err := client.Send(ctx, "+123", "test message"); err == nil {
		t.Fatal("expected error for non-existent socket")
	}

	// Verify fallback log was written
	path := filepath.Join(logDir, "failed_alerts.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fallback log missing: %v", err)
	}
	if !strings.Contains(string(data), "test message") {
		t.Fatalf("fallback log missing message: %s", string(data))
	}
}

func setupMockServer(t *testing.T, response string, opts ...ClientOption) (net.Listener, *Client) {
	t.Helper()
	dir := t.TempDir()
	socket := filepath.Join(dir, "signal.sock")

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		scanner := bufio.NewScanner(conn)
		if scanner.Scan() {
			var req map[string]interface{}
			if err := json.Unmarshal(scanner.Bytes(), &req); err == nil {
				if req["type"] == "send" {
					_, _ = conn.Write([]byte(response + "\n"))
				}
			}
		}
	}()

	// Need a small delay for the goroutine to start listening
	time.Sleep(10 * time.Millisecond)
	return listener, NewClient(socket, opts...)
}
