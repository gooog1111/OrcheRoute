package callserver

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

func telemostTestPeer(t *testing.T, m *Manager, n string, lan bool, max uint64) (Client, *telemostLease) {
	t.Helper()
	client, err := m.CreateClient(CreateClientInput{Name: n, AllowLAN: &lan, TrafficLimitBytes: max})
	if err != nil {
		t.Fatal(err)
	}
	profile := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat(n, 32), KeyHex: strings.Repeat("ba", 32)}
	policy := TelemostEntitlement{ClientID: client.ID, AllowLAN: lan, TrafficLimitBytes: max}
	if err := m.PublishTelemostEntry(policy, profile); err != nil {
		t.Fatal(err)
	}
	return client, m.telemost[client.ID].lease
}

func TestTelemostEgressSeparatesLANTrafficAndPinsResolvedIP(t *testing.T) {
	m, _ := configuredManager(t)
	_, restricted := telemostTestPeer(t, m, "1", false, 0)
	_, permitted := telemostTestPeer(t, m, "2", true, 0)
	var dialed []string
	e := telemostEgress{manager: m, lookup: func(_ context.Context, _, _ string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("::ffff:192.168.10.2")}, nil
	}, dial: func(_ context.Context, network, addr string) (net.Conn, error) {
		dialed = append(dialed, network+":"+addr)
		a, b := net.Pipe()
		t.Cleanup(func() { _ = b.Close() })
		return a, nil
	}}
	if _, err := e.open(t.Context(), restricted, "rebound.test:443"); !errors.Is(err, errTelemostTarget) {
		t.Fatalf("restricted lookup reached LAN: %v", err)
	}
	if _, err := e.open(t.Context(), permitted, "169.254.169.254:80"); !errors.Is(err, errTelemostTarget) {
		t.Fatalf("LAN access granted link-local access: %v", err)
	}
	conn, err := e.open(t.Context(), permitted, "rebound.test:443")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if len(dialed) != 1 || dialed[0] != "tcp:192.168.10.2:443" {
		t.Fatalf("policy dial did not get exactly the validated address: %#v", dialed)
	}
	m.WithdrawTelemostEntry(permitted.id)
	if _, err := conn.Write([]byte("x")); !errors.Is(err, errTelemostDenied) {
		t.Fatalf("withdrawn session retained egress: %v", err)
	}
}

func TestTelemostEgressSharesOneLimitAcrossStreams(t *testing.T) {
	m, now := configuredManager(t)
	client, permit := telemostTestPeer(t, m, "1", false, 7)
	peer := make(chan net.Conn, 2)
	e := telemostEgress{manager: m, dial: func(context.Context, string, string) (net.Conn, error) {
		a, b := net.Pipe()
		peer <- b
		return a, nil
	}}
	first, err := e.open(t.Context(), permit, "203.0.113.1:443")
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.open(t.Context(), permit, "203.0.113.2:443")
	if err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	defer first.Close()
	defer second.Close()
	for i := 0; i < 2; i++ {
		remote := <-peer
		go func() { defer remote.Close(); _, _ = io.Copy(io.Discard, remote) }()
	}
	results := make(chan int, 2)
	for _, conn := range []net.Conn{first, second} {
		go func() { n, _ := conn.Write([]byte("123456")); results <- n }()
	}
	total := 0
	deadline := time.After(time.Second)
	for i := 0; i < 2; i++ {
		select {
		case n := <-results:
			total += n
		case <-deadline:
			t.Fatal("parallel writes stalled")
		}
	}
	if total != 7 {
		t.Fatalf("parallel connections forwarded %d of 7 bytes", total)
	}
	if _, err := e.open(t.Context(), permit, "203.0.113.3:443"); !errors.Is(err, errTelemostDenied) {
		t.Fatalf("quota was not enforced before persisting traffic: %v", err)
	}
	if err := errors.Join(first.Close(), second.Close()); err != nil {
		t.Fatal(err)
	}
	m2, err := Open(m.path)
	if err != nil {
		t.Fatal(err)
	}
	m2.now = func() time.Time { return now }
	for _, got := range m2.PublicConfig().Clients {
		if got.ID == client.ID && got.TrafficUsedBytes == 7 && !got.Available {
			return
		}
	}
	t.Fatal("accounted traffic did not persist across reopen")
}
