package minecraft

import (
	"context"
	"log/slog"
	"net"

	"github.com/sandertv/go-raknet"
	"github.com/sandertv/gophertunnel/minecraft/internal"
)

// RakNet is an implementation of a RakNet v10 Network.
//
// Deprecated: Minecraft Bedrock Edition has moved to NetherNet. Use [NetherNet] instead.
type RakNet struct {
	l *slog.Logger
}

// logger returns the logger used by RakNet, falling back to a discard handler if unset.
func (r RakNet) logger() *slog.Logger {
	if r.l == nil {
		return slog.New(internal.DiscardHandler{})
	}
	return r.l.With("net origin", "raknet")
}

// DialContext ...
func (r RakNet) DialContext(ctx context.Context, address string) (net.Conn, error) {
	return raknet.Dialer{ErrorLog: r.logger()}.DialContext(ctx, address)
}

// PingContext ...
func (r RakNet) PingContext(ctx context.Context, address string) (response []byte, err error) {
	return raknet.Dialer{ErrorLog: r.logger()}.PingContext(ctx, address)
}

// Listen ...
func (r RakNet) Listen(address string) (NetworkListener, error) {
	return raknet.ListenConfig{ErrorLog: r.logger()}.Listen(address)
}

// init registers the RakNet network.
func init() {
	RegisterNetwork("raknet", func(l *slog.Logger) Network { return RakNet{l: l} })
}
