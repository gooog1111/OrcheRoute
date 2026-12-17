package callserver

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

// telemostFront exposes a local SOCKS endpoint to the room carrier. Its sole
// permitted destination is the private TLS gateway; no client-supplied host
// is resolved or dialed by the outer carrier.
type telemostFront struct {
	socks   net.Listener
	gateway *http.Server
	mu      sync.Mutex
	conns   map[net.Conn]struct{}
	closed  bool
}

func startTelemostFront(ctx context.Context, cert tls.Certificate, egress telemostEgress) (*telemostFront, error) {
	if len(cert.Certificate) == 0 || cert.PrivateKey == nil || egress.manager == nil || (egress.dial == nil && egress.route == nil) {
		return nil, errors.New("call_server_telemost_front_config_invalid")
	}
	lc := net.ListenConfig{}
	socks, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	listener, err := lc.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		_ = socks.Close()
		return nil, err
	}
	config := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, NextProtos: []string{"http/1.1"}}
	server := &http.Server{Handler: telemostGateway{egress: egress}, ReadHeaderTimeout: 10 * time.Second, MaxHeaderBytes: 4096}
	front := &telemostFront{socks: socks, gateway: server, conns: make(map[net.Conn]struct{})}
	go func() { _ = server.Serve(tls.NewListener(listener, config)) }()
	go front.run(listener.Addr().String())
	return front, nil
}

func (f *telemostFront) Address() string { return f.socks.Addr().String() }

func (f *telemostFront) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil
	}
	f.closed = true
	for conn := range f.conns {
		_ = conn.Close()
	}
	return errors.Join(f.socks.Close(), f.gateway.Close())
}

func (f *telemostFront) run(gateway string) {
	for {
		conn, err := f.socks.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		if f.closed || len(f.conns) >= 128 {
			f.mu.Unlock()
			_ = conn.Close()
			continue
		}
		f.conns[conn] = struct{}{}
		f.mu.Unlock()
		go func() {
			defer func() {
				_ = conn.Close()
				f.mu.Lock()
				delete(f.conns, conn)
				f.mu.Unlock()
			}()
			serveTelemostSOCKS(conn, gateway)
		}()
	}
}

func serveTelemostSOCKS(c net.Conn, gateway string) {
	if c.SetDeadline(time.Now().Add(10*time.Second)) != nil {
		return
	}
	var p [257]byte
	if _, err := io.ReadFull(c, p[:2]); err != nil || p[0] != 5 || p[1] == 0 {
		return
	}
	methods := p[:int(p[1])]
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	allowed := false
	for _, method := range methods {
		allowed = allowed || method == 0
	}
	if !allowed {
		_, _ = c.Write([]byte{5, 255})
		return
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return
	}
	if _, err := io.ReadFull(c, p[:5]); err != nil || p[0] != 5 || p[1] != 1 || p[2] != 0 || p[3] != 3 || p[4] == 0 {
		return
	}
	length := int(p[4])
	if _, err := io.ReadFull(c, p[:length+2]); err != nil {
		return
	}
	host, _, _ := strings.Cut(wire.GatewayAddress, ":")
	if !strings.EqualFold(string(p[:length]), host) || binary.BigEndian.Uint16(p[length:length+2]) != 443 {
		_, _ = c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	u, err := net.DialTimeout("tcp4", gateway, 3*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer u.Close()
	if _, err := c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); err != nil || c.SetDeadline(time.Time{}) != nil {
		return
	}
	copyTelemostBothWays(c, u, c)
}

func copyTelemostBothWays(client, upstream net.Conn, bufferedReader io.Reader) {
	drain := func(dst, source net.Conn, reader io.Reader) {
		if _, err := io.Copy(dst, reader); err == nil {
			if half, ok := dst.(interface{ CloseWrite() error }); ok && half.CloseWrite() == nil {
				return
			}
		}
		_ = dst.Close()
		_ = source.Close()
	}
	done := make(chan struct{})
	go func() {
		drain(upstream, client, bufferedReader)
		close(done)
	}()
	drain(client, upstream, upstream)
	<-done
	_ = client.Close()
	_ = upstream.Close()
}
