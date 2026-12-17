package callserver

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
)

// telemostGateway accepts CONNECT only after end-to-end TLS authentication.
// Its listener is private to the room service. The plain room proxy must
// never be allowed to dial anything except that listener.
type telemostGateway struct{ egress telemostEgress }

func (g telemostGateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || r.Method != http.MethodConnect || r.ProtoMajor != 1 || r.URL.Host == "" ||
		r.URL.User != nil || r.URL.Path != "" || r.URL.RawQuery != "" || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// Reuse the Basic decoder without modifying the caller's request.
	if g.egress.manager == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	credentials := r.Header.Get("Proxy-Authorization")
	auth := &http.Request{Header: http.Header{"Authorization": {credentials}}}
	user, secret, ok := auth.BasicAuth()
	if !ok || len(user) != 32 || len(secret) != 64 || strings.ContainsAny(user, "\r\n") {
		w.WriteHeader(http.StatusProxyAuthRequired)
		return
	}
	lease := g.egress.manager.telemostGatewayLease(user, secret)
	if lease == nil {
		w.WriteHeader(http.StatusProxyAuthRequired)
		return
	}
	h, ok := w.(http.Hijacker)
	if !ok {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	upstream, err := g.egress.open(r.Context(), lease, r.URL.Host)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	defer upstream.Close()
	client, rw, err := h.Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	// net/http deadlines for headers no longer apply after CONNECT.
	_ = client.SetDeadline(time.Time{})
	if _, err := rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil || rw.Flush() != nil {
		return
	}
	copyTelemostBothWays(client, upstream, rw.Reader)
}

func (m *Manager) telemostGatewayLease(user, secret string) *telemostLease {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, entry := range m.telemost {
		if entry.entry.Gateway == nil || subtle.ConstantTimeCompare([]byte(user), []byte(entry.entry.ClientID)) != 1 ||
			subtle.ConstantTimeCompare([]byte(secret), []byte(entry.entry.Gateway.AuthKey)) != 1 {
			continue
		}
		if _, _, ok := m.telemostClientLocked(entry.lease); ok {
			return entry.lease
		}
	}
	return nil
}
