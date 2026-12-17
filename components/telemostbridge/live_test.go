package telemostbridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/proxy"
)

// TestLiveRoom verifies an actual encrypted round trip through two participants
// in an explicitly supplied room. The only reachable destination is a loopback
// HTTP fixture; the test does not set up a public proxy or touch an existing VPN.
func TestLiveRoom(t *testing.T) {
	room := os.Getenv("ORCHEROUTE_TEST_TELEMOST_ROOM")
	if room == "" {
		t.Skip("opt-in Telemost test room was not supplied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 85*time.Second)
	defer cancel()
	var key [32]byte
	var id [16]byte
	var payload [64]byte
	rand.Read(key[:])
	rand.Read(id[:])
	rand.Read(payload[:])
	p := Profile{Room: room, KeyHex: hex.EncodeToString(key[:]), ClientID: hex.EncodeToString(id[:])}
	var echoRequests, socksRequests atomic.Int64
	t.Cleanup(func() {
		t.Logf("fixture milestones: policy SOCKS requests=%d, HTTP requests=%d", socksRequests.Load(), echoRequests.Load())
	})
	echo := newLoopback(t)
	httpServer := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		echoRequests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/probe" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 65))
		if err != nil || !bytes.Equal(b, payload[:]) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write(b)
	})}
	t.Cleanup(func() { _ = httpServer.Close() })
	go func() { _ = httpServer.Serve(echo) }()
	upstream := newLoopback(t)
	_, echoPort, err := net.SplitHostPort(echo.Addr().String())
	if err != nil {
		t.Fatal("could not resolve fixture port")
	}
	// This local policy proxy resolves exactly one reserved name to the
	// fixture. The engine's restrictions on literal private IPs stay enabled.
	fixtureName := net.JoinHostPort("orcheroute-echo.invalid", echoPort)
	go serveFixtureSOCKS(upstream, fixtureName, echo.Addr().String(), func() { socksRequests.Add(1) })
	serverDone, clientDone := make(chan error, 1), make(chan error, 1)
	go func() { serverDone <- RunServer(ctx, p, upstream.Addr().String()) }()
	if err := roundTripRoom(ctx, p, fixtureName, payload[:], serverDone, clientDone); err != nil {
		t.Fatal(err)
	}
	t.Log("Telemost transported and returned the exact loopback fixture payload")
}

func roundTripRoom(ctx context.Context, p Profile, fixtureName string, payload []byte, serverDone <-chan error, clientDone chan error) error {
	ready := make(chan string, 1)
	go func() { clientDone <- RunClient(ctx, p, "127.0.0.1:0", func(addr string) { ready <- addr }) }()
	var bind string
	select {
	case bind = <-ready:
	case <-serverDone:
		return fmt.Errorf("Telemost server ended before client readiness")
	case <-clientDone:
		return fmt.Errorf("Telemost client ended before readiness")
	case <-ctx.Done():
		return fmt.Errorf("Telemost client did not become ready")
	}
	dialer, err := proxy.SOCKS5("tcp", bind, nil, &net.Dialer{Timeout: 4 * time.Second})
	if err != nil {
		return fmt.Errorf("invalid local client listener")
	}
	transport := &http.Transport{DialContext: dialer.(proxy.ContextDialer).DialContext, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, Timeout: 15 * time.Second}
	endpoint := "http://" + fixtureName + "/probe"
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("could not create fixture request")
		}
		resp, err := httpClient.Do(req)
		if err == nil {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, 65))
			_ = resp.Body.Close()
			if readErr == nil && resp.StatusCode == http.StatusOK && bytes.Equal(body, payload) {
				return nil
			}
		}
		select {
		case <-serverDone:
			return fmt.Errorf("Telemost server ended before the data round trip")
		case <-clientDone:
			return fmt.Errorf("Telemost client ended before the data round trip")
		case <-ctx.Done():
			return fmt.Errorf("Telemost data round trip did not complete")
		case <-time.After(time.Second):
		}
	}
}

func newLoopback(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func serveFixtureSOCKS(l net.Listener, expected, localEcho string, accepted func()) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		if accepted != nil {
			accepted()
		}
		go func() { defer c.Close(); _ = fixtureConnect(c, expected, localEcho) }()
	}
}

func TestFixtureEgressAcceptsOnlyTheFixtureAndReturnsData(t *testing.T) {
	echo := newLoopback(t)
	policy := newLoopback(t)
	const expected = "orcheroute-echo.invalid:12345"
	go serveFixtureSOCKS(policy, expected, echo.Addr().String(), nil)
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.Copy(w, io.LimitReader(r.Body, 64)) })}
	defer server.Close()
	go func() { _ = server.Serve(echo) }()
	dialer, err := proxy.SOCKS5("tcp", policy.Addr().String(), nil, &net.Dialer{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{DialContext: dialer.(proxy.ContextDialer).DialContext, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	c := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	if conn, err := dialer.Dial("tcp", "other.invalid:12345"); err == nil {
		_ = conn.Close()
		t.Fatal("an unrelated destination reached the fixture")
	}
	resp, err := c.Post("http://"+expected, "text/plain", bytes.NewBufferString("telemost-fixture"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || string(body) != "telemost-fixture" {
		t.Fatalf("fixture did not return the exact payload: %v", err)
	}
}

func fixtureConnect(c net.Conn, expected, localEcho string) error {
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	var greeting [2]byte
	if _, err := io.ReadFull(c, greeting[:]); err != nil {
		return err
	}
	if greeting[0] != 5 || greeting[1] == 0 {
		return fmt.Errorf("invalid greeting")
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return err
	}
	if !bytes.Contains(methods, []byte{0}) {
		return fmt.Errorf("expected no-auth fixture method")
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return err
	}
	var request [5]byte
	if _, err := io.ReadFull(c, request[:]); err != nil {
		return err
	}
	if !bytes.Equal(request[:4], []byte{5, 1, 0, 3}) || request[4] == 0 {
		_, _ = c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return fmt.Errorf("only the fixture domain is permitted")
	}
	name := make([]byte, int(request[4])+2)
	if _, err := io.ReadFull(c, name); err != nil {
		return err
	}
	specified := net.JoinHostPort(string(name[:len(name)-2]), strconv.Itoa(int(binary.BigEndian.Uint16(name[len(name)-2:]))))
	if specified != expected {
		_, _ = c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return fmt.Errorf("egress forbidden")
	}
	peer, err := net.DialTimeout("tcp4", localEcho, time.Second)
	if err != nil {
		return err
	}
	defer peer.Close()
	_ = peer.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(peer, c); _ = peer.(*net.TCPConn).CloseWrite(); close(done) }()
	_, err = io.Copy(c, peer)
	_ = c.SetReadDeadline(time.Now())
	<-done
	return err
}
