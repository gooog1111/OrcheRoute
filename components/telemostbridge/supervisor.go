package telemostbridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/openlibrecommunity/olcrtc/pkg/olcrtc/tunnel"
)

const (
	firstRejoin = 2 * time.Second
	maxRejoin   = time.Minute
	stableRun   = 2 * time.Minute
)

// ServeRoom stays in the room without clients. If the provider ends the
// session, it rejoins the same room until ctx is canceled.
// onRetry, if set, reports the delay before each new attempt.
func ServeRoom(ctx context.Context, p Profile, upstream string, onRetry func(time.Duration)) error {
	cfg, err := serverConfig(p, upstream, nil)
	if err != nil {
		return err
	}
	serveConfiguredRoom(ctx, cfg, onRetry)
	return nil
}

// ServeGatewayRoom can carry several peers but offers them only the supplied
// loopback gateway. That gateway must restrict the sole outer destination and
// authenticate each peer again before opening any egress stream.
func ServeGatewayRoom(ctx context.Context, room, key, upstream string, onRetry func(time.Duration)) error {
	const unusedID = "10000000000000000000000000000000"
	cfg, err := serverConfig(Profile{Room: room, KeyHex: key, ClientID: unusedID}, upstream, nil)
	if err != nil {
		return err
	}
	cfg.AuthHook = gatewayPeer
	serveConfiguredRoom(ctx, cfg, onRetry)
	return nil
}

func gatewayPeer(device string, _ map[string]any) (string, error) {
	if len(device) != 32 || strings.Trim(device, "0") == "" {
		return "", errPeerDenied
	}
	if _, err := hex.DecodeString(device); err != nil {
		return "", errPeerDenied
	}
	var session [16]byte
	rand.Read(session[:])
	return hex.EncodeToString(session[:]), nil
}

func serveConfiguredRoom(ctx context.Context, cfg tunnel.Config, onRetry func(time.Duration)) {
	maintainRoom(ctx, func(ctx context.Context) {
		// Run may also return nil when the provider ends the session.
		// Do not pass upstream errors to onRetry: they may contain the room URL.
		_ = tunnel.New(cfg).Run(ctx)
	}, onRetry)
}

func maintainRoom(ctx context.Context, run func(context.Context), onRetry func(time.Duration)) {
	delay := firstRejoin
	for ctx.Err() == nil {
		started := time.Now()
		run(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) >= stableRun {
			delay = firstRejoin
		}
		if onRetry != nil {
			onRetry(delay)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		delay = min(delay*2, maxRejoin)
	}
}
