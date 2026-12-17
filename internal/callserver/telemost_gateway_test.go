package callserver

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
	"golang.org/x/net/proxy"
)

func TestTelemostGatewayRequiresInnerAuthAndTunnelsTCP(t *testing.T) {
	m, now := configuredManager(t)
	client, initial := telemostTestPeer(t, m, "1", false, 0)
	opened := make(chan string, 2)
	h := telemostGateway{egress: telemostEgress{manager: m, dial: func(_ context.Context, _, addr string) (net.Conn, error) {
		opened <- addr
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			p := make([]byte, 4)
			if _, err := io.ReadFull(b, p); err == nil {
				_, _ = b.Write(p)
			}
		}()
		return a, nil
	}}}
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	leaf := fixture.Certificate()
	front, err := startTelemostFront(t.Context(), fixture.TLS.Certificates[0], h.egress)
	if err != nil {
		t.Fatal(err)
	}
	defer front.Close()
	carrier, err := proxy.SOCKS5("tcp", front.Address(), nil, &net.Dialer{Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if bypass, err := carrier.Dial("tcp", "example.test:443"); err == nil {
		_ = bypass.Close()
		t.Fatal("outer room carrier could bypass the authenticated gateway")
	}
	fingerprint := sha256.Sum256(leaf.Raw)
	entry := m.telemost[initial.id].entry
	if err := m.PublishTelemostGateway(TelemostEntitlement{ClientID: client.ID}, entry.Profile, hex.EncodeToString(fingerprint[:])); err != nil {
		t.Fatal(err)
	}
	encoded, err := m.ClientProfile(client.ID)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(encoded, "\n")
	active, err := wire.Decode(lines[len(lines)-1], now)
	if err != nil || active.Gateway == nil || active.Gateway.AuthKey == active.KeyHex || active.Gateway.AuthKey == client.SubscriptionToken {
		t.Fatal("an independently authenticated gateway profile was not issued")
	}
	trusted := fixture.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	trusted.ServerName = "example.com"
	trusted.InsecureSkipVerify = true // This test verifies the exact certificate from the private profile instead.
	trusted.VerifyConnection = func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) != 1 || sha256.Sum256(state.PeerCertificates[0].Raw) != fingerprint {
			return fmt.Errorf("unexpected test certificate")
		}
		return nil
	}
	request := func(password, target string) (net.Conn, *bufio.Reader, int) {
		t.Helper()
		raw, err := carrier.Dial("tcp", wire.GatewayAddress)
		if err != nil {
			t.Fatal(err)
		}
		conn := tls.Client(raw, trusted)
		t.Cleanup(func() { _ = conn.Close() })
		_ = conn.SetDeadline(time.Now().Add(time.Second))
		if err := conn.Handshake(); err != nil {
			t.Fatal(err)
		}
		credential := base64.StdEncoding.EncodeToString([]byte(active.ClientID + ":" + password))
		if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Authorization: Basic %s\r\n\r\n", target, target, credential); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(conn)
		res, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
		if err != nil {
			t.Fatal(err)
		}
		return conn, reader, res.StatusCode
	}
	if conn, _, status := request(active.KeyHex, "203.0.113.1:443"); status != http.StatusProxyAuthRequired {
		_ = conn.Close()
		t.Fatalf("room key alone granted egress: %d", status)
	}
	if conn, _, status := request(active.Gateway.AuthKey, "10.0.0.1:443"); status != http.StatusForbidden {
		_ = conn.Close()
		t.Fatalf("gateway ignored subscriber LAN policy: %d", status)
	}
	conn, reader, status := request(active.Gateway.AuthKey, "203.0.113.1:443")
	if status != http.StatusOK {
		t.Fatalf("authorized CONNECT failed: %d", status)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("test")); err != nil {
		t.Fatal(err)
	}
	var got [4]byte
	if _, err := io.ReadFull(reader, got[:]); err != nil || string(got[:]) != "test" {
		t.Fatalf("tunneled byte round trip failed: %v", err)
	}
	if len(opened) != 1 || <-opened != "203.0.113.1:443" {
		t.Fatal("denied traffic reached the platform dialer")
	}
}
