package telemostbridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"

	"github.com/openlibrecommunity/olcrtc/pkg/olcrtc/client"
	"github.com/openlibrecommunity/olcrtc/pkg/olcrtc/tunnel"
)

const carrier = "vp8channel"

var errPeerDenied = errors.New("telemost: client not authorized")

// RunClient starts a local TCP SOCKS adapter. The caller owns its context and
// must wait for the real data path before reporting a VPN as connected.
func RunClient(ctx context.Context, p Profile, address string, ready func(string)) error {
	return runClient(ctx, p, address, "", "", ready)
}

// RunProtectedClient requires authentication on the process-local listener.
// The caller must install platform socket protection before starting it.
func RunProtectedClient(ctx context.Context, p Profile, user, password string, ready func(string)) error {
	if user == "" || password == "" {
		return errors.New("telemost: local proxy authentication required")
	}
	return runClient(ctx, p, "127.0.0.1:0", user, password, ready)
}

func runClient(ctx context.Context, p Profile, address, user, password string, ready func(string)) error {
	p, err := p.validated()
	if err != nil {
		return err
	}
	if _, _, err := loopback(address, true); err != nil {
		return err
	}
	c := client.New(client.Config{
		Provider: "telemost", Transport: carrier, RoomURL: p.Room, KeyHex: p.KeyHex,
		LocalAddr: address, SOCKSUser: user, SOCKSPass: password, DeviceID: p.ClientID, UDPDisabled: true,
	})
	return c.RunWithAddress(ctx, ready)
}

// RunServer uses a caller-owned local SOCKS egress. A missing policy endpoint
// must not silently switch to unrestricted direct egress.
func RunServer(ctx context.Context, p Profile, upstream string) error {
	return runServer(ctx, p, upstream, nil)
}

func runServer(ctx context.Context, p Profile, upstream string, opened func(string, string, map[string]any)) error {
	cfg, err := serverConfig(p, upstream, opened)
	if err != nil {
		return err
	}
	return tunnel.New(cfg).Run(ctx)
}

func serverConfig(p Profile, upstream string, opened func(string, string, map[string]any)) (tunnel.Config, error) {
	p, err := p.validated()
	if err != nil {
		return tunnel.Config{}, err
	}
	host, port, err := loopback(upstream, false)
	if err != nil {
		return tunnel.Config{}, err
	}
	return tunnel.Config{
		Provider: "telemost", Transport: carrier, RoomURL: p.Room, KeyHex: p.KeyHex,
		SOCKSProxyAddr: host, SOCKSProxyPort: port, AuthHook: authorize(p.ClientID),
		OnSessionOpen: opened,
	}, nil
}

func authorize(expected string) tunnel.AuthFunc {
	return func(device string, _ map[string]any) (string, error) {
		if subtle.ConstantTimeCompare([]byte(device), []byte(expected)) != 1 {
			return "", errPeerDenied
		}
		var session [16]byte
		rand.Read(session[:])
		return hex.EncodeToString(session[:]), nil
	}
}
