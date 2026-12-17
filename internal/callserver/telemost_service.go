package callserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

type TelemostServiceConfig struct {
	Binary      string
	Room        string
	RoomKey     string
	Certificate tls.Certificate
	Manager     *Manager
	Lookup      func(context.Context, string, string) ([]netip.Addr, error)
	Dial        func(context.Context, string, string) (net.Conn, error)
	Route       func(context.Context, string, netip.AddrPort) (net.Conn, error)
}

// TelemostService owns a room independently of the current subscriber list.
// Its lifetime is that of the server config, not an individual request or VPN.
type TelemostService struct {
	cancel context.CancelFunc
	done   chan struct{}
	joined atomic.Bool
}

func StartTelemostService(ctx context.Context, config TelemostServiceConfig) (*TelemostService, error) {
	if !filepath.IsAbs(config.Binary) {
		return nil, errors.New("call_server_telemost_binary_required")
	}
	return startTelemostService(ctx, config, executeTelemostCarrier)
}

type telemostCarrier func(context.Context, string, []byte, func(string)) error

func startTelemostService(parent context.Context, cfg TelemostServiceConfig, run telemostCarrier) (*TelemostService, error) {
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	const unusedID = "10000000000000000000000000000000"
	room, err := (wire.Profile{Room: cfg.Room, KeyHex: cfg.RoomKey, ClientID: unusedID}).Validate()
	if err != nil {
		return nil, err
	}
	front, err := startTelemostFront(parent, cfg.Certificate, telemostEgress{manager: cfg.Manager, lookup: cfg.Lookup, dial: cfg.Dial, route: cfg.Route})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	s := &TelemostService{cancel: cancel, done: make(chan struct{})}
	fingerprint := sha256.Sum256(cfg.Certificate.Certificate[0])
	pin := hex.EncodeToString(fingerprint[:])
	config, _ := json.Marshal(map[string]string{"room": room.Room, "key": room.KeyHex, "address": front.Address()})
	go func() {
		defer close(s.done)
		defer cancel()
		defer front.Close()
		published := make(map[string]bool)
		defer withdrawTelemostOwned(cfg.Manager, published)
		// A single coalescing notification keeps all publication on this
		// goroutine; sidecar stdout is never blocked by saving subscriptions.
		event := make(chan struct{}, 1)
		result := make(chan struct{})
		go func() {
			defer close(result)
			_ = run(ctx, cfg.Binary, config, func(step string) {
				switch step {
				case "room_joined":
					s.joined.Store(true)
				case "room_rejoining":
					s.joined.Store(false)
				default:
					return
				}
				select {
				case event <- struct{}{}:
				default:
				}
			})
		}()
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		defer s.joined.Store(false)
		for {
			select {
			case <-ctx.Done():
				<-result
				return
			case <-result:
				return
			case <-event:
			case <-tick.C:
			}
			if s.joined.Load() {
				syncTelemostOwned(cfg.Manager, room, pin, published)
			} else {
				withdrawTelemostOwned(cfg.Manager, published)
			}
		}
	}()
	return s, nil
}

func (s *TelemostService) Joined() bool { return s.joined.Load() }

func (s *TelemostService) Done() <-chan struct{} { return s.done }

func (s *TelemostService) Close() error {
	s.cancel()
	<-s.done
	return nil
}

func executeTelemostCarrier(ctx context.Context, binary string, config []byte, report func(string)) error {
	cmd := exec.CommandContext(ctx, binary, "gateway-server")
	cmd.Stdin = bytes.NewReader(config)
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 1024), 4096)
	for scanner.Scan() {
		var message struct {
			Event string `json:"event"`
		}
		if json.Unmarshal(scanner.Bytes(), &message) == nil {
			report(message.Event)
		}
	}
	if err := scanner.Err(); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}

func syncTelemostOwned(m *Manager, room wire.Profile, pin string, published map[string]bool) {
	type plan struct {
		entitlement TelemostEntitlement
		id          string
	}
	m.mu.Lock()
	var plans []plan
	for _, client := range m.data.Clients {
		if !client.AvailableAt(m.now()) {
			continue
		}
		psk, err := client.Profile.PSKBytes()
		if err != nil {
			continue
		}
		h := hmac.New(sha256.New, psk)
		_, _ = h.Write([]byte("orcheroute-telemost-device-v1\x00" + room.Room))
		plans = append(plans, plan{m.telemostEntitlementLocked(client), hex.EncodeToString(h.Sum(nil)[:16])})
	}
	m.mu.Unlock()
	current := make(map[string]bool)
	for _, p := range plans {
		profile := room
		profile.ClientID = p.id
		if m.PublishTelemostGateway(p.entitlement, profile, pin) == nil {
			current[p.entitlement.ClientID] = true
		}
	}
	for id := range published {
		if !current[id] {
			m.WithdrawTelemostEntry(id)
			delete(published, id)
		}
	}
	for id := range current {
		published[id] = true
	}
}

func withdrawTelemostOwned(m *Manager, published map[string]bool) {
	for id := range published {
		m.WithdrawTelemostEntry(id)
		delete(published, id)
	}
}
