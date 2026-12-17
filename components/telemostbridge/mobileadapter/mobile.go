// Package mobileadapter provides the lifecycle used by Android VpnService.
package mobileadapter

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge"
	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
	olcmobile "github.com/openlibrecommunity/olcrtc/mobile"
)

// SocketProtector is implemented by Android's VpnService.
type SocketProtector interface{ Protect(fd int) bool }

type state struct {
	Status   string `json:"status"`
	Address  string `json:"address,omitempty"`
	User     string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type launcher func(context.Context, telemostbridge.Profile, string, string, func(string)) error
type controller struct {
	mu                sync.Mutex
	cancel            context.CancelFunc
	state             state
	run               launcher
	installProtection func(SocketProtector) func()
}

var android = controller{run: telemostbridge.RunProtectedClient, installProtection: protectSockets}

func protectSockets(protector SocketProtector) func() {
	var rt olcmobile.Runtime
	rt.SetProtector(protector)
	return func() { rt.SetProtector(nil) }
}

// Start is non-blocking and does not expose a SOCKS endpoint before the remote
// handshake and the local listen have both succeeded.
func Start(profile string, protector SocketProtector) string {
	return android.start(profile, protector)
}

// Status returns the current state for the VPN owner; the ready state contains
// private loopback credentials. Do not send it to UI, logs or diagnostics.
func Status() string { return android.status() }

func Stop() { android.stop() }

func (c *controller) start(raw string, protector SocketProtector) string {
	if protector == nil {
		return "telemost_socket_protection_required"
	}
	entry, err := wire.Decode(raw, time.Now())
	if err != nil {
		return "telemost_invalid_or_expired_profile"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		return "telemost_already_running"
	}
	var secret [32]byte
	rand.Read(secret[:])
	user, pass := hex.EncodeToString(secret[:16]), hex.EncodeToString(secret[16:])
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel, c.state = cancel, state{Status: "starting"}
	go c.serve(ctx, cancel, entry.Profile, protector, user, pass)
	return ""
}

func (c *controller) serve(ctx context.Context, cancel context.CancelFunc, profile wire.Profile, protector SocketProtector, user, pass string) {
	cleanup := c.installProtection(protector)
	previous := log.Writer()
	log.SetOutput(logFilter{
		out:    previous,
		redact: strings.NewReplacer(profile.Room, "[room]", profile.ClientID, "[client]", profile.KeyHex, "[key]", user, "[username]", pass, "[password]"),
	})
	_ = c.run(ctx, telemostbridge.Profile(profile), user, pass, func(address string) {
		p, err := netip.ParseAddrPort(address)
		if err != nil || p.Addr() != netip.MustParseAddr("127.0.0.1") || p.Port() == 0 {
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() == nil {
			c.state = state{Status: "ready", Address: address, User: user, Password: pass}
		}
	})
	cleanup()
	log.SetOutput(previous)
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() == nil {
		c.state = state{Status: "failed"}
	} else {
		c.state = state{Status: "stopped"}
	}
	cancel()
	c.cancel = nil
}

func (c *controller) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.state = state{Status: "stopping"}
		c.cancel()
	}
}

func (c *controller) status() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.state
	if s.Status == "" {
		s.Status = "stopped"
	}
	data, _ := json.Marshal(s)
	return string(data)
}

type logFilter struct {
	out    io.Writer
	redact *strings.Replacer
}

func (l logFilter) Write(b []byte) (int, error) {
	_, err := io.WriteString(l.out, l.redact.Replace(string(b)))
	return len(b), err
}
