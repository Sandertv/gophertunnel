package minecraft

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/endpoint"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// NetherNet is an implementation of a NetherNet network, a WebRTC-based transport layer protocol.
// A valid Signaling implementation must be provided before use.
type NetherNet struct {
	// Signaling is the interface used to exchange connection details with the remote peers.
	// When set to nil, either [endpoint.Client] or [endpoint.Handler] will be created and used.
	// If [endpoint.Client] is specified, the network cannot listen on an address.
	// If [endpoint.Handler] is specified, the network cannot dial or ping a remote server.
	Signaling nethernet.Signaling

	// Dialer specifies options for establishing a connection with DialContext.
	Dialer nethernet.Dialer
	// ListenConfig specifies options for listening for connections with Listen.
	ListenConfig nethernet.ListenConfig
	// Log is the logger used by default for Dialer and ListenConfig.
	// It is useful when registering this network from RegisterNetwork.
	Log *slog.Logger
}

// Ensure the connection returned by NetherNet.DialContext has the optional
// packet methods used by Encoder and Decoder, even though DialContext returns it
// as a net.Conn.
var _ packet.TransportCapabilities = (*nethernet.Conn)(nil)

// DialContext establishes a connection with the remote NetherNet network using the address.
func (n NetherNet) DialContext(ctx context.Context, address string) (net.Conn, error) {
	if n.Signaling == nil {
		n.Signaling = endpoint.NewClient()
	}
	if n.Dialer.Log == nil && n.Log != nil {
		n.Dialer.Log = n.Log
	}
	return n.Dialer.DialContext(ctx, address, n.Signaling)
}

// DialContextIdentity establishes a connection with the remote NetherNet peer using the
// JWT token issued by the auth service and the private key bound to the Minecraft connection.
// If [nethernet.Dialer.Identity] is already set, that identity is used instead. If the JWT token
// passed is an empty string, DialContextIdentity will attempt to generate a self-signed identity.
func (n NetherNet) DialContextIdentity(ctx context.Context, address string, token string, privateKey *ecdsa.PrivateKey) (net.Conn, error) {
	if n.Dialer.Identity == nil {
		if token == "" {
			// Vanilla client uses a hard-coded domain as the issuer for the self-signed JWT token when offline.
			var err error
			n.Dialer.Identity, err = nethernet.SelfSignedIdentity(privateKey, "https://authorization.franchise.minecraft-services.net/")
			if err != nil {
				return nil, fmt.Errorf("generate self signed identity: %w", err)
			}
		} else {
			env, err := authEnv(ctx)
			if err != nil {
				return nil, fmt.Errorf("request authorization environment: %w", err)
			}
			n.Dialer.Identity = &nethernet.Identity{
				PrivateKey: privateKey,
				Token:      token,
				// We need to append '/' on the URL if not present.
				Domain: env.Issuer.JoinPath().String(),
			}
		}
	}
	return n.DialContext(ctx, address)
}

// PingContext sends a ping to the specified address if the [NetherNet.Signaling]
// supports sending a ping request to the remote server. Otherwise, it returns an error.
// If [NetherNet.Signaling] is nil, [endpoint.Client] will be created and used instead.
// The address must be an HTTP/HTTPS URL with a port.
func (n NetherNet) PingContext(ctx context.Context, address string) ([]byte, error) {
	if n.Signaling == nil {
		n.Signaling = endpoint.NewClient()
	}
	if p, ok := n.Signaling.(pinger); ok {
		return p.PingContext(ctx, address)
	}
	return nil, errors.New("minecraft: NetherNet.PingContext: not supported")
}

// Ensure that the default Signaling Client implementation used by NetherNet satisfies
// the pinger interface.
var _ pinger = (*endpoint.Client)(nil)

// pinger is implemented by [nethernet.Signaling] that support sending
// ping requests to remote servers.
type pinger interface {
	PingContext(ctx context.Context, address string) ([]byte, error)
}

// Listen creates a NetherNet listener using the [NetherNet.Signaling] implementation.
// If [NetherNet.Signaling] is nil, a plain HTTP signaling server is started on TCP at address while
// WebRTC game traffic is carried over UDP. Configure [NetherNet.ListenConfig] to supply a persistent
// identity key or custom signaling (such as TLS).
// Unlike [PingContext] and [DialContext], the address should be formatted as 'ip:port'.
func (n NetherNet) Listen(address string) (_ NetworkListener, err error) {
	var closeFunc func() error
	if n.Signaling == nil {
		server, err := endpoint.Serve(address)
		if err != nil {
			return nil, fmt.Errorf("serve HTTP: %w", err)
		}
		n.Signaling = server
		closeFunc = server.Close
	}
	if n.ListenConfig.Log == nil && n.Log != nil {
		n.ListenConfig.Log = n.Log
	}
	l, err := n.ListenConfig.Listen(n.Signaling)
	if err != nil {
		if closeFunc != nil {
			if err2 := closeFunc(); err2 != nil {
				err = errors.Join(err, fmt.Errorf("close HTTP server: %w", err2))
			}
		}
		return nil, err
	}
	return netherNetListener{NetworkListener: l, signaling: n.Signaling, close: closeFunc}, nil
}

// netherNetListener implements [NetworkListener] with additional handling
// to close the HTTP server together with the underlying NetworkListener.
type netherNetListener struct {
	NetworkListener
	signaling nethernet.Signaling
	// close is a function for closing the HTTP server used to listen.
	// It is only set if the caller did not specify [NetherNet.Signaling]
	// when calling [NetherNet.Listen].
	close func() error
}

// PongData forwards pong data to the underlying listener. If an [endpoint.Handler]
// rejects a Spectator game mode (unsupported by go-nethernet <= v1.0.28), the game mode
// field falls back to Survival so the status update is not dropped.
func (n netherNetListener) PongData(data []byte) {
	if _, ok := n.signaling.(*endpoint.Handler); ok {
		if _, err := endpoint.RakNetPongData(data); err != nil {
			frag := strings.Split(string(data), ";")
			if len(frag) > 8 && strings.EqualFold(strings.TrimSpace(frag[8]), "spectator") {
				frag[8] = "Survival"
				data = []byte(strings.Join(frag, ";"))
			}
		}
	}
	n.NetworkListener.PongData(data)
}

// Close closes the underlying NetworkListener along with the HTTP server.
func (n netherNetListener) Close() (err error) {
	if err2 := n.NetworkListener.Close(); err2 != nil {
		err = errors.Join(err, err2)
	}
	if n.close != nil {
		if err2 := n.close(); err2 != nil {
			err = errors.Join(err, fmt.Errorf("close HTTP server: %w", err2))
		}
	}
	return err
}

// init registers the NetherNet network.
func init() {
	RegisterNetwork("nethernet", func(l *slog.Logger) Network {
		return NetherNet{Log: l}
	})
}
