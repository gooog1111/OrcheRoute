// Package wire encodes the private Telemost entry in an OrcheRoute subscription.
package wire

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	Prefix         = "orcheroute://telemost/"
	GatewayAddress = "orcheroute-egress.invalid:443"
	version        = 1
	maxEntry       = 2048
	canonicalRoom  = "https://telemost.yandex.ru/j/"
)

var (
	ErrRoom    = errors.New("telemost: invalid room link")
	ErrKey     = errors.New("telemost: invalid tunnel key")
	ErrPeer    = errors.New("telemost: invalid client identifier")
	ErrEntry   = errors.New("telemost: invalid subscription entry")
	ErrExpired = errors.New("telemost: expired subscription entry")
)

type Profile struct {
	Room     string `json:"room"`
	KeyHex   string `json:"key"`
	ClientID string `json:"client_id"`
}

type Entry struct {
	Profile
	Name      string   `json:"name,omitempty"`
	ExpiresAt int64    `json:"expires_at,omitempty"`
	Gateway   *Gateway `json:"gateway,omitempty"`
}

// Gateway adds end-to-end TLS over the room transport. AuthKey is unique to
// this subscriber and never sent in the outer carrier handshake.
type Gateway struct {
	CertPin string `json:"cert_sha256"`
	AuthKey string `json:"auth_key"`
}

func (g Gateway) Validate() (Gateway, error) {
	for _, value := range []string{g.CertPin, g.AuthKey} {
		b, err := hex.DecodeString(value)
		if err != nil || len(b) != 32 || strings.Trim(value, "0") == "" {
			return Gateway{}, ErrEntry
		}
	}
	return Gateway{CertPin: strings.ToLower(g.CertPin), AuthKey: strings.ToLower(g.AuthKey)}, nil
}

type payload struct {
	Version int `json:"version"`
	Entry
}

// RoomURL accepts only Telemost invites, never arbitrary signaling hosts.
func RoomURL(input string) (string, error) {
	raw := strings.TrimSpace(input)
	id := raw
	if strings.Contains(raw, ":") {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.RawPath != "" || u.Fragment != "" ||
			(!strings.EqualFold(u.Host, "telemost.yandex.ru") && !strings.EqualFold(u.Host, "telemost.360.yandex.ru")) {
			return "", ErrRoom
		}
		var ok bool
		id, ok = strings.CutPrefix(u.Path, "/j/")
		if !ok {
			return "", ErrRoom
		}
	}
	if len(id) < 6 || len(id) > 24 || strings.ContainsFunc(id, func(r rune) bool { return r < '0' || r > '9' }) {
		return "", ErrRoom
	}
	return canonicalRoom + id, nil
}

func (p Profile) Validate() (Profile, error) {
	u, err := RoomURL(p.Room)
	if err != nil {
		return Profile{}, err
	}
	key, err := hex.DecodeString(p.KeyHex)
	if err != nil || len(key) != 32 || strings.Trim(p.KeyHex, "0") == "" {
		return Profile{}, ErrKey
	}
	id, err := hex.DecodeString(p.ClientID)
	if err != nil || len(id) != 16 || strings.Trim(p.ClientID, "0") == "" {
		return Profile{}, ErrPeer
	}
	p.Room, p.KeyHex, p.ClientID = u, strings.ToLower(p.KeyHex), strings.ToLower(p.ClientID)
	return p, nil
}

func (e Entry) validated(now time.Time) (Entry, error) {
	p, err := e.Profile.Validate()
	if err != nil {
		return Entry{}, err
	}
	if len(e.Name) > 256 || !utf8.ValidString(e.Name) || strings.ContainsFunc(e.Name, unicode.IsControl) || e.ExpiresAt < 0 {
		return Entry{}, ErrEntry
	}
	if e.ExpiresAt > 0 && now.Unix() >= e.ExpiresAt {
		return Entry{}, ErrExpired
	}
	e.Profile, e.Name = p, strings.TrimSpace(e.Name)
	if e.Gateway != nil {
		g, err := e.Gateway.Validate()
		if err != nil || g.AuthKey == p.KeyHex {
			return Entry{}, ErrEntry
		}
		e.Gateway = &g
	}
	return e, nil
}

// Encode returns a private link. Its content must not be logged.
func Encode(e Entry, now time.Time) (string, error) {
	e, err := e.validated(now)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(payload{Version: version, Entry: e})
	if err != nil {
		return "", ErrEntry
	}
	link := Prefix + base64.RawURLEncoding.EncodeToString(data)
	if len(link) > maxEntry {
		return "", ErrEntry
	}
	return link, nil
}

func Decode(uri string, now time.Time) (Entry, error) {
	raw, ok := strings.CutPrefix(uri, Prefix)
	if !ok || len(uri) > maxEntry || strings.ContainsAny(raw, "\r\n") {
		return Entry{}, ErrEntry
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || !utf8.Valid(data) {
		return Entry{}, ErrEntry
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p payload
	if dec.Decode(&p) != nil || dec.Decode(new(json.RawMessage)) != io.EOF || p.Version != version {
		return Entry{}, ErrEntry
	}
	return p.Entry.validated(now)
}
