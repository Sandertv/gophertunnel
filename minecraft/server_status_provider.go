package minecraft

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/df-mc/go-nethernet/endpoint"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// ServerStatusProvider represents a type that is able to provide the visual status of a server, in specific
// its MOTD, the amount of online players and the player limit displayed in the server list.
// These providers may be used to display different information in the server list. Although they overwrite
// the maximum players and online players maintained by a Listener in the server list, these values are not
// changed and will still be used internally to check if players are able to be connected. Players will still
// be disconnected if the maximum player count as set in the ListenConfig.MaximumPlayers field of a Listener
// is reached (unless ListenConfig.MaximumPlayers is 0).
type ServerStatusProvider interface {
	// ServerStatus returns the server status which includes the MOTD/server name, amount of online players
	// and the amount of maximum players.
	// The player count and max players of the minecraft.Listener that calls this method is passed.
	ServerStatus(playerCount, maxPlayers int) ServerStatus
}

// ServerStatus holds the information shown in the Minecraft server list. They have no impact on the listener
// functionality-wise.
type ServerStatus struct {
	// ServerName is the name or MOTD of the server, as shown in the server list.
	ServerName string
	// ServerName is the sub-name or sub-MOTD of the server, as shown in the friend list.
	ServerSubName string
	// PlayerCount is the current amount of players displayed in the list.
	PlayerCount int
	// MaxPlayers is the maximum amount of players in the server. If set to 0, MaxPlayers is set to
	// PlayerCount + 1.
	MaxPlayers int
	// GameType is the default game mode of the server, as shown in the friend list. It is one of
	// packet.GameTypeSurvival, packet.GameTypeCreative, packet.GameTypeAdventure or packet.GameTypeSpectator;
	// any other value is advertised as Survival.
	GameType int
}

// ListenerStatusProvider is the default ServerStatusProvider of a Listener. It displays a static server name/
// MOTD and displays the player count and maximum amount of players of the server.
type ListenerStatusProvider struct {
	// name is the name of the server, or the MOTD, that is displayed in the server list.
	name string
	// subName is the sub-name of the server, or the MOTD, that is displayed in the friend list.
	subName string
}

// NewStatusProvider creates a ListenerStatusProvider that displays the server name passed.
func NewStatusProvider(serverName, serverSubName string) ListenerStatusProvider {
	return ListenerStatusProvider{name: serverName, subName: serverSubName}
}

// ServerStatus ...
func (l ListenerStatusProvider) ServerStatus(playerCount, maxPlayers int) ServerStatus {
	return ServerStatus{
		ServerName:    l.name,
		ServerSubName: l.subName,
		PlayerCount:   playerCount,
		MaxPlayers:    maxPlayers,
	}
}

// ForeignStatusProvider is a ServerStatusProvider that provides the status of a target server to the Listener
// so that the MOTD, player count etc. is copied.
type ForeignStatusProvider struct {
	addr    string
	network Network
	querier statusQuerier

	mu     sync.Mutex
	status ServerStatus

	cancel context.CancelFunc
}

// statusQuerier is implemented by NetherNet signaling clients (such as [*endpoint.Client]) that can query
// structured server status directly without converting through RakNet pong strings.
type statusQuerier interface {
	Status(ctx context.Context, address string) (endpoint.Status, error)
}

// NewForeignStatusProvider creates a ForeignStatusProvider that uses the status of the server running at the
// target address. If addr contains a URL scheme, it is queried over [NetherNet] as an HTTP/HTTPS endpoint URL
// with a port; otherwise it is treated as a legacy RakNet UDP host:port address. An error is returned if the
// address is invalid. Close must be called if the ForeignStatusProvider is discarded.
func NewForeignStatusProvider(addr string) (*ForeignStatusProvider, error) {
	if addr == "" {
		return nil, errors.New("address must be a NetherNet HTTP/HTTPS URL with port or a RakNet host:port")
	}
	if strings.Contains(addr, "://") {
		return NewForeignStatusProviderNetwork(NetherNet{}, addr)
	}
	return NewForeignStatusProviderNetwork(RakNet{}, addr)
}

// NewForeignStatusProviderNetwork creates a ForeignStatusProvider that polls the target address over the
// [Network] implementation passed. An error is returned if network is nil or addr is invalid for the network.
// Close must be called if the ForeignStatusProvider is discarded.
func NewForeignStatusProviderNetwork(network Network, addr string) (*ForeignStatusProvider, error) {
	if network == nil {
		return nil, errors.New("minecraft: NewForeignStatusProviderNetwork: nil network")
	}
	if addr == "" {
		return nil, errors.New("minecraft: NewForeignStatusProviderNetwork: empty address")
	}

	var querier statusQuerier
	switch n := network.(type) {
	case NetherNet:
		if n.Signaling == nil {
			n.Signaling = endpoint.NewClient()
		}
		if q, ok := n.Signaling.(statusQuerier); ok {
			if err := validateEndpointURL(addr); err != nil {
				return nil, err
			}
			querier = q
		}
		network = n
	case *NetherNet:
		if n == nil {
			return nil, errors.New("minecraft: NewForeignStatusProviderNetwork: nil network")
		}
		copyN := *n
		if copyN.Signaling == nil {
			copyN.Signaling = endpoint.NewClient()
		}
		if q, ok := copyN.Signaling.(statusQuerier); ok {
			if err := validateEndpointURL(addr); err != nil {
				return nil, err
			}
			querier = q
		}
		network = copyN
	case RakNet:
		if _, err := net.ResolveUDPAddr("udp", addr); err != nil {
			return nil, err
		}
	case *RakNet:
		if n == nil {
			return nil, errors.New("minecraft: NewForeignStatusProviderNetwork: nil network")
		}
		if _, err := net.ResolveUDPAddr("udp", addr); err != nil {
			return nil, err
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	f := &ForeignStatusProvider{
		addr:    addr,
		network: network,
		querier: querier,
		cancel:  cancel,
	}
	go f.update(ctx)
	return f, nil
}

// validateEndpointURL checks that addr is an HTTP/HTTPS NetherNet endpoint URL with a non-empty host,
// valid non-zero TCP port, and no path.
func validateEndpointURL(addr string) error {
	u, err := url.Parse(addr)
	if err != nil {
		return fmt.Errorf("address must be an HTTP/HTTPS URL with port: %w", err)
	}
	host, portStr, err := net.SplitHostPort(u.Host)
	if err != nil {
		return fmt.Errorf("address must be an HTTP/HTTPS URL with port: %s", addr)
	}
	port, err := strconv.ParseUint(portStr, 10, 16)
	if (u.Scheme != "https" && u.Scheme != "http") || host == "" || err != nil || port == 0 || u.Path != "" {
		return fmt.Errorf("address must be an HTTP/HTTPS URL with port: %s", addr)
	}
	return nil
}

// ServerStatus returns the ServerStatus of the target server.
func (f *ForeignStatusProvider) ServerStatus(int, int) ServerStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

// Close closes the ForeignStatusProvider and stops polling it. Close always returns nil.
func (f *ForeignStatusProvider) Close() error {
	f.cancel()
	return nil
}

// update updates the status every second and cancels when Close is called.
func (f *ForeignStatusProvider) update(ctx context.Context) {
	f.poll(ctx)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			f.poll(ctx)
		case <-ctx.Done():
			return
		}
	}
}

// poll fetches the latest status from the remote server.
func (f *ForeignStatusProvider) poll(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Second*5)
	defer cancel()
	if f.querier != nil {
		status, err := f.querier.Status(ctx, f.addr)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.status = ServerStatus{
			ServerName:    status.ServerName,
			ServerSubName: status.LevelName,
			PlayerCount:   status.PlayerCount,
			MaxPlayers:    status.MaxPlayerCount,
			GameType:      status.GameType,
		}
		f.mu.Unlock()
		return
	}
	data, err := f.network.PingContext(ctx, f.addr)
	if err != nil {
		return
	}
	f.mu.Lock()
	f.status = ParsePongData(data)
	f.mu.Unlock()
}

// ParsePongData parses the unconnected pong data passed into the relevant fields of a ServerStatus struct.
func ParsePongData(pong []byte) ServerStatus {
	frag := splitPong(string(pong))
	if len(frag) < 8 {
		return ServerStatus{ServerName: "Invalid pong data"}
	}
	serverName := frag[1]
	serverSubName := frag[7]
	online, err := strconv.Atoi(frag[4])
	if err != nil {
		return ServerStatus{ServerName: "Invalid player count"}
	}
	max, err := strconv.Atoi(frag[5])
	if err != nil {
		return ServerStatus{ServerName: "Invalid max player count"}
	}
	status := ServerStatus{
		ServerName:    serverName,
		ServerSubName: serverSubName,
		PlayerCount:   online,
		MaxPlayers:    max,
	}
	// The game mode field is optional and, like the client, an unknown mode does not invalidate the pong.
	if len(frag) > 8 {
		status.GameType = parseGameType(frag[8])
	}
	return status
}

// gameTypeName returns the pong string for a ServerStatus.GameType. Types without a pong string are
// advertised as Survival.
func gameTypeName(gameType int) string {
	switch gameType {
	case packet.GameTypeCreative:
		return "Creative"
	case packet.GameTypeAdventure:
		return "Adventure"
	case packet.GameTypeSpectator:
		return "Spectator"
	}
	return "Survival"
}

// parseGameType converts the game mode string of a pong to a ServerStatus.GameType. Unknown modes are
// treated as Survival.
func parseGameType(v string) int {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "creative":
		return packet.GameTypeCreative
	case "adventure":
		return packet.GameTypeAdventure
	case "spectator":
		return packet.GameTypeSpectator
	}
	return packet.GameTypeSurvival
}
