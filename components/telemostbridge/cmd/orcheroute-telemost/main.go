// orcheroute-telemost runs an isolated Telemost client or server adapter.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge"
	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

type config struct {
	Room      string `json:"room"`
	KeyHex    string `json:"key"`
	ClientID  string `json:"client_id"`
	Address   string `json:"address"`
	Profile   string `json:"profile,omitempty"`
	Name      string `json:"name,omitempty"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
}

var errInvalidConfig = errors.New("telemost: invalid input configuration")
var errUsage = errors.New("usage: orcheroute-telemost server|gateway-server|client|profile (JSON configuration on stdin)")

func readConfig(r io.Reader) (config, error) {
	const limit = 8 << 10
	var cfg config
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(raw) > limit {
		return config{}, errInvalidConfig
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&cfg); err != nil {
		return config{}, errInvalidConfig
	}
	if err := d.Decode(new(json.RawMessage)); err != io.EOF {
		return config{}, errInvalidConfig
	}
	return cfg, nil
}

func run(ctx context.Context, args []string, input io.Reader, out io.Writer) error {
	if len(args) != 1 || (args[0] != "server" && args[0] != "gateway-server" && args[0] != "client" && args[0] != "profile") {
		return errUsage
	}
	cfg, err := readConfig(input)
	if err != nil {
		return err
	}
	p := telemostbridge.Profile{Room: cfg.Room, KeyHex: cfg.KeyHex, ClientID: cfg.ClientID}
	if args[0] == "profile" {
		if cfg.Profile != "" || cfg.Address != "" {
			return errInvalidConfig
		}
		link, err := wire.Encode(wire.Entry{Profile: wire.Profile(p), Name: cfg.Name, ExpiresAt: cfg.ExpiresAt}, time.Now())
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, link)
		return err
	}
	if cfg.Name != "" || cfg.ExpiresAt != 0 {
		return errInvalidConfig
	}
	if cfg.Profile != "" {
		if args[0] != "client" || p != (telemostbridge.Profile{}) {
			return errInvalidConfig
		}
		entry, err := wire.Decode(cfg.Profile, time.Now())
		if err != nil {
			return err
		}
		p = telemostbridge.Profile(entry.Profile)
	}
	if args[0] == "server" || args[0] == "gateway-server" {
		var events sync.Mutex
		report := func(event string, delay int) {
			events.Lock()
			defer events.Unlock()
			_ = json.NewEncoder(out).Encode(struct {
				Event string `json:"event"`
				Delay int    `json:"retry_in_seconds,omitempty"`
			}{event, delay})
		}
		retry := func(delay time.Duration) {
			report("room_rejoining", int(delay/time.Second))
		}
		if args[0] == "gateway-server" {
			if cfg.ClientID != "" {
				return errInvalidConfig
			}
			previous := log.Writer()
			log.SetOutput(readyMonitor{ready: func() { report("room_joined", 0) }})
			defer log.SetOutput(previous)
			return telemostbridge.ServeGatewayRoom(ctx, p.Room, p.KeyHex, cfg.Address, retry)
		}
		return telemostbridge.ServeRoom(ctx, p, cfg.Address, retry)
	}
	return telemostbridge.RunClient(ctx, p, cfg.Address, func(local string) {
		_ = json.NewEncoder(out).Encode(map[string]string{"event": "socks_listening", "address": local})
	})
}

type readyMonitor struct{ ready func() }

func (m readyMonitor) Write(p []byte) (int, error) {
	// This is the pinned carrier's post-Connect message. Keep the known
	// milestone only; third-party output can contain private room URLs.
	if bytes.HasSuffix(p, []byte(" Link connected\n")) || bytes.Equal(p, []byte("Link connected\n")) {
		m.ready()
	}
	return len(p), nil
}

func main() {
	log.SetOutput(io.Discard) // Upstream debug output is not part of the private control protocol.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		// Upstream errors can contain private invitation URLs. Do not expose
		// their text on the control interface or in the operator summary.
		if errors.Is(err, errInvalidConfig) || errors.Is(err, telemostbridge.ErrRoom) || errors.Is(err, telemostbridge.ErrKey) ||
			errors.Is(err, telemostbridge.ErrPeer) || errors.Is(err, telemostbridge.ErrLocalAddress) ||
			errors.Is(err, wire.ErrEntry) || errors.Is(err, wire.ErrExpired) ||
			errors.Is(err, errUsage) {
			fmt.Fprintln(os.Stderr, err)
		} else {
			fmt.Fprintln(os.Stderr, "telemost: transport stopped")
		}
		os.Exit(1)
	}
}
