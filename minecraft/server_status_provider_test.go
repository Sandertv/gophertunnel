package minecraft

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet/endpoint"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestNewForeignStatusProviderValidation(t *testing.T) {
	t.Parallel()
	for _, addr := range []string{
		"",
		"udp://127.0.0.1:19132",
		"http://127.0.0.1",
		"http://:19132",
		"http://127.0.0.1:0",
		"http://127.0.0.1:70000",
		"https://play.example.com:19132/extra",
		"https://play.example.com:19132/",
		"not-a-valid-address",
	} {
		p, err := NewForeignStatusProvider(addr)
		if err == nil {
			_ = p.Close()
			t.Errorf("NewForeignStatusProvider(%q) succeeded, want error", addr)
		}
	}

	// Legacy RakNet host:port addresses remain accepted for backwards compatibility.
	for _, addr := range []string{
		"127.0.0.1:19132",
		"[::1]:19132",
	} {
		p, err := NewForeignStatusProvider(addr)
		if err != nil {
			t.Errorf("NewForeignStatusProvider(%q): unexpected error: %v", addr, err)
			continue
		}
		_ = p.Close()
	}

	if _, err := NewForeignStatusProviderNetwork(nil, "http://127.0.0.1:19132"); err == nil {
		t.Error("NewForeignStatusProviderNetwork(nil, ...) succeeded, want error")
	}
	if _, err := NewForeignStatusProviderNetwork((*NetherNet)(nil), "http://127.0.0.1:19132"); err == nil {
		t.Error("NewForeignStatusProviderNetwork((*NetherNet)(nil), ...) succeeded, want error")
	}
	if _, err := NewForeignStatusProviderNetwork(NetherNet{}, "127.0.0.1:19132"); err == nil {
		t.Error("NewForeignStatusProviderNetwork(NetherNet{}, host:port) succeeded, want error")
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

	waitForStatus(t, p, func(s ServerStatus) bool {
		return s.ServerName == "Test Server" &&
			s.ServerSubName == "Lobby" &&
			s.PlayerCount == 12 &&
			s.MaxPlayers == 100 &&
			s.GameType == packet.GameTypeCreative
	})

	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Close must be idempotent.
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestForeignStatusProviderNetworkCustomClient(t *testing.T) {
	t.Parallel()
	var sawClientInfo atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("version") == "1.26.70" && q.Get("protocol") == "944" && q.Get("platform") == "1" {
			sawClientInfo.Store(true)
		}
		_, _ = io.WriteString(w, `{"name":"Custom;Server","level":"Hub;1","players":3,"maxPlayers":20,"gameType":2}`)
	}))
	t.Cleanup(server.Close)

	client := endpoint.ClientConfig{
		HTTPClient: server.Client(),
		ClientInfo: endpoint.ClientInfo{
			Version:  "1.26.70",
			Protocol: 944,
			Platform: 1,
		},
	}.New()

	p, err := NewForeignStatusProviderNetwork(NetherNet{Signaling: client}, server.URL)
	if err != nil {
		t.Fatalf("NewForeignStatusProviderNetwork: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })

	waitForStatus(t, p, func(s ServerStatus) bool {
		return s.ServerName == "Custom;Server" &&
			s.ServerSubName == "Hub;1" &&
			s.PlayerCount == 3 &&
			s.MaxPlayers == 20 &&
			s.GameType == packet.GameTypeAdventure
	})
	if !sawClientInfo.Load() {
		t.Fatal("expected custom endpoint.Client ClientInfo query parameters to be sent")
	}
}

type stubPingNetwork struct {
	pong []byte
}

func (stubPingNetwork) DialContext(context.Context, string) (net.Conn, error) {
	panic("unexpected DialContext")
}

func (s stubPingNetwork) PingContext(context.Context, string) ([]byte, error) {
	return s.pong, nil
}

func (stubPingNetwork) Listen(string) (NetworkListener, error) {
	panic("unexpected Listen")
}

func TestForeignStatusProviderNetworkCustomNetwork(t *testing.T) {
	t.Parallel()
	netStub := stubPingNetwork{
		pong: []byte("MCPE;Custom Net;944;1.26.70;7;50;12345;World;Creative;1;19132;19132;0;0;"),
	}
	p, err := NewForeignStatusProviderNetwork(netStub, "custom-target")
	if err != nil {
		t.Fatalf("NewForeignStatusProviderNetwork: %v", err)
	}
	t.Cleanup(func() { _ = p.Close() })

	waitForStatus(t, p, func(s ServerStatus) bool {
		return s.ServerName == "Custom Net" &&
			s.ServerSubName == "World" &&
			s.PlayerCount == 7 &&
			s.MaxPlayers == 50 &&
			s.GameType == packet.GameTypeCreative
	})
}

func TestForeignStatusProviderCloseCancelsInFlightPoll(t *testing.T) {
	t.Parallel()
	started := make(chan struct{}, 1)
	cancelled := make(chan struct{}, 1)
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
			select {
			case cancelled <- struct{}{}:
			default:
			}
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	p, err := NewForeignStatusProvider(server.URL)
	if err != nil {
		t.Fatalf("NewForeignStatusProvider: %v", err)
	}

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial poll request")
	}

	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for in-flight poll request to cancel on Close")
	}
}

func TestListenerNetherNetPongDataSemicolonsAndSpectator(t *testing.T) {
	t.Parallel()
	handler := endpoint.HandlerConfig{}.New()
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	netListener, err := (NetherNet{Signaling: handler}).Listen("")
	if err != nil {
		t.Fatalf("NetherNet.Listen: %v", err)
	}
	t.Cleanup(func() { _ = netListener.Close() })

	l := &Listener{
		cfg: ListenConfig{
			StatusProvider: statusFunc(func(int, int) ServerStatus {
				return ServerStatus{
					ServerName:    "Hello;World",
					ServerSubName: "Sub;Title",
					PlayerCount:   5,
					MaxPlayers:    20,
					GameType:      packet.GameTypeSpectator,
				}
			}),
		},
		listener: netListener,
		group:    new(ListenerGroup),
	}
	l.updatePongData()

	resp, err := httpServer.Client().Get(httpServer.URL + "/v1/join")
	if err != nil {
		t.Fatalf("GET /v1/join: %v", err)
	}
	defer resp.Body.Close()

	var status endpoint.Status
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatalf("decode /v1/join status: %v", err)
	}
	if status.ServerName != "Hello World" {
		t.Fatalf("ServerName = %q, want %q", status.ServerName, "Hello World")
	}
	if status.LevelName != "Sub Title" {
		t.Fatalf("LevelName = %q, want %q", status.LevelName, "Sub Title")
	}
	if status.PlayerCount != 5 || status.MaxPlayerCount != 20 {
		t.Fatalf("players = %d/%d, want 5/20", status.PlayerCount, status.MaxPlayerCount)
	}
}

type statusFunc func(playerCount, maxPlayers int) ServerStatus

func (f statusFunc) ServerStatus(playerCount, maxPlayers int) ServerStatus {
	return f(playerCount, maxPlayers)
}

func waitForStatus(t *testing.T, p *ForeignStatusProvider, match func(ServerStatus) bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		s := p.ServerStatus(0, 0)
		if match(s) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for expected status; last = %+v", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
