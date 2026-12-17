package callserver

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

var (
	errTelemostDenied = errors.New("call_server_telemost_access_denied")
	errTelemostTarget = errors.New("call_server_telemost_destination_denied")
)

// A lease identifies an admitted generation, never a credential from the
// network. The transport must authenticate the subscriber separately.
type telemostLease struct {
	id          string
	connections map[*telemostConn]struct{}
}

type telemostMeter struct {
	reserved, rx, tx uint64
	active           int
}

type telemostEgress struct {
	manager *Manager
	lookup  func(context.Context, string, string) ([]netip.Addr, error)
	// This dialer must be supplied by the platform route policy. No direct
	// fallback is available. It receives the validated IP, not a DNS name.
	dial  func(context.Context, string, string) (net.Conn, error)
	route func(context.Context, string, netip.AddrPort) (net.Conn, error)
}

func (m *Manager) telemostClientLocked(lease *telemostLease) (Client, TelemostEntitlement, bool) {
	if lease == nil {
		return Client{}, TelemostEntitlement{}, false
	}
	record, ok := m.telemost[lease.id]
	if !ok || record.lease != lease {
		return Client{}, TelemostEntitlement{}, false
	}
	for _, client := range m.data.Clients {
		if client.ID == lease.id && client.AvailableAt(m.now()) && record.policy == m.telemostEntitlementLocked(client) &&
			record.issuedForToken == client.SubscriptionToken {
			return client, record.policy, true
		}
	}
	return Client{}, TelemostEntitlement{}, false
}

func (e telemostEgress) open(ctx context.Context, lease *telemostLease, target string) (net.Conn, error) {
	if e.manager == nil || (e.dial == nil && e.route == nil) {
		return nil, errTelemostDenied
	}
	host, port, err := net.SplitHostPort(target)
	p, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || p == 0 || host == "" {
		return nil, errTelemostTarget
	}
	m := e.manager
	m.mu.Lock()
	_, policy, ok := m.telemostClientLocked(lease)
	m.mu.Unlock()
	if !ok {
		return nil, errTelemostDenied
	}
	ip, ipErr := netip.ParseAddr(host)
	addresses := []netip.Addr{ip}
	if ipErr != nil {
		if e.lookup == nil {
			return nil, errTelemostTarget
		}
		addresses, err = e.lookup(ctx, "ip", host)
		if err != nil {
			return nil, errTelemostTarget
		}
	}
	var lastErr error = errTelemostTarget
	for _, address := range addresses {
		if address.Zone() != "" || !telemostAddressAllowed(address.Unmap(), policy.AllowLAN) {
			continue
		}
		m.mu.Lock()
		client, current, valid := m.telemostClientLocked(lease)
		if !valid || current != policy {
			m.mu.Unlock()
			return nil, errTelemostDenied
		}
		if !telemostHasBudget(client, m.telemostMeter[lease.id]) {
			m.mu.Unlock()
			return nil, errTelemostDenied
		}
		m.mu.Unlock()
		var conn net.Conn
		var err error
		if e.route != nil {
			conn, err = e.route(ctx, host, netip.AddrPortFrom(address.Unmap(), uint16(p)))
		} else {
			conn, err = e.dial(ctx, "tcp", net.JoinHostPort(address.Unmap().String(), strconv.FormatUint(p, 10)))
		}
		if err != nil {
			lastErr = err
			continue
		}
		wrapped := &telemostConn{Conn: conn, manager: m, lease: lease}
		m.mu.Lock()
		_, _, valid = m.telemostClientLocked(lease)
		if valid {
			if m.telemostMeter == nil {
				m.telemostMeter = make(map[string]*telemostMeter)
			}
			meter := m.telemostMeter[lease.id]
			if meter == nil {
				meter = new(telemostMeter)
				m.telemostMeter[lease.id] = meter
			}
			meter.active++
			if lease.connections == nil {
				lease.connections = make(map[*telemostConn]struct{})
			}
			lease.connections[wrapped] = struct{}{}
		}
		m.mu.Unlock()
		if !valid {
			_ = conn.Close()
			return nil, errTelemostDenied
		}
		if policy.ExpiresAt > 0 {
			if err := conn.SetDeadline(time.Unix(policy.ExpiresAt, 0)); err != nil {
				_ = wrapped.Close()
				return nil, err
			}
		}
		return wrapped, nil
	}
	return nil, lastErr
}

var telemostSharedLAN = netip.MustParsePrefix("100.64.0.0/10")
var telemostFakeIP = netip.MustParsePrefix("198.18.0.0/15")

func telemostAddressAllowed(addr netip.Addr, allowLAN bool) bool {
	if !addr.IsValid() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() || telemostFakeIP.Contains(addr) {
		return false
	}
	return addr.IsGlobalUnicast() && (allowLAN || (!addr.IsPrivate() && !telemostSharedLAN.Contains(addr)))
}

func telemostHasBudget(client Client, meter *telemostMeter) bool {
	return telemostBudget(client, meter, 1) != 0
}

func telemostBudget(client Client, meter *telemostMeter, maxBytes uint64) uint64 {
	remaining := client.Profile.TrafficLimitBytes
	if remaining == 0 {
		return maxBytes
	}
	if meter == nil {
		meter = &telemostMeter{}
	}
	for _, used := range []uint64{client.TrafficRXBytes, client.TrafficTXBytes, meter.rx, meter.tx, meter.reserved} {
		if used >= remaining {
			return 0
		}
		remaining -= used
	}
	return min(remaining, maxBytes)
}

type telemostConn struct {
	net.Conn
	manager  *Manager
	lease    *telemostLease
	close    sync.Once
	closeErr error
}

func (c *telemostConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	m := c.manager
	m.mu.Lock()
	client, _, ok := m.telemostClientLocked(c.lease)
	limit := telemostBudget(client, m.telemostMeter[c.lease.id], uint64(len(p)))
	m.mu.Unlock()
	if !ok || limit == 0 {
		return 0, errTelemostDenied
	}
	// Do not reserve a blocking read: idle downstream must not consume the
	// budget needed to upload the request that starts a response.
	n, err := c.Conn.Read(p[:limit])
	m.mu.Lock()
	defer m.mu.Unlock()
	client, _, ok = m.telemostClientLocked(c.lease)
	meter := m.telemostMeter[c.lease.id]
	if !ok || meter == nil {
		return 0, errTelemostDenied
	}
	allowed := telemostBudget(client, meter, uint64(n))
	meter.tx += allowed
	if int(allowed) < n {
		return int(allowed), errTelemostDenied
	}
	return n, err
}

func (c *telemostConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	m := c.manager
	m.mu.Lock()
	client, _, ok := m.telemostClientLocked(c.lease)
	meter := m.telemostMeter[c.lease.id]
	limit := uint64(0)
	if ok && meter != nil {
		limit = telemostBudget(client, meter, uint64(len(p)))
		meter.reserved += limit
	}
	m.mu.Unlock()
	if limit == 0 {
		return 0, errTelemostDenied
	}
	n, err := c.Conn.Write(p[:limit])
	m.mu.Lock()
	meter.reserved -= limit
	meter.rx += uint64(n)
	if meter.active == 0 && meter.reserved == 0 {
		err = errors.Join(err, m.flushTelemostMeterLocked(c.lease.id, meter))
	}
	m.mu.Unlock()
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func (c *telemostConn) Close() error {
	c.close.Do(func() {
		c.closeErr = c.Conn.Close()
		m := c.manager
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(c.lease.connections, c)
		meter := m.telemostMeter[c.lease.id]
		meter.active--
		if meter.reserved == 0 {
			c.closeErr = errors.Join(c.closeErr, m.flushTelemostMeterLocked(c.lease.id, meter))
		}
	})
	return c.closeErr
}

func (c *telemostConn) CloseWrite() error {
	if conn, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return conn.CloseWrite()
	}
	return c.Close()
}

func (m *Manager) flushTelemostMeterLocked(id string, meter *telemostMeter) error {
	if meter.rx != 0 || meter.tx != 0 {
		candidate := m.data
		candidate.Clients = append([]Client(nil), m.data.Clients...)
		for i := range candidate.Clients {
			client := &candidate.Clients[i]
			if client.ID != id {
				continue
			}
			client.TrafficRXBytes += meter.rx
			client.TrafficTXBytes += meter.tx
			client.LastSeenAt = max(client.LastSeenAt, m.now().Unix())
			if err := m.saveLocked(candidate); err != nil {
				return err
			}
			m.data = candidate
			break
		}
		meter.rx, meter.tx = 0, 0
	}
	if meter.active == 0 {
		delete(m.telemostMeter, id)
	}
	return nil
}
