package minecraft

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestNewForeignStatusProviderValidation(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{
		"",
		"127.0.0.1:19132",
		"udp://127.0.0.1:19132",
		"http://127.0.0.1",
		"http://:19132",
		"https://play.example.com:19132/extra",
	} {
		p, err := NewForeignStatusProvider(addr)
		if err == nil {
			_ = p.Close()
			t.Errorf("NewForeignStatusProvider(%q) succeeded, want error", addr)
		}
	}
}

func TestForeignStatusProviderPollsNetherNetStatus(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/join" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"name":"Test Server","level":"Lobby","players":12,"maxPlayers":100,"gameType":1}`)
	}))
	t.Cleanup(server.Close)

	p, err := NewForeignStatusProvider(server.URL)
	if err != nil {
		t.Fatalf("NewForeignStatusProvider(%q): %v", server.URL, err)
	}
	t.Cleanup(func() { _ = p.Close() })

	deadline := time.Now().Add(3 * time.Second)
	for {
		status := p.ServerStatus(0, 0)
		if status.ServerName == "Test Server" {
			if status.ServerSubName != "Lobby" || status.PlayerCount != 12 || status.MaxPlayers != 100 || status.GameType != packet.GameTypeCreative {
				t.Fatalf("ServerStatus = %+v, want Lobby 12/100 Creative", status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for status; last = %+v", status)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Close must be idempotent.
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}
