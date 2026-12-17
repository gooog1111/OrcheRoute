// Package telemostbridge is the optional Telemost transport adapter.
package telemostbridge

import (
	"errors"
	"net"
	"net/netip"
	"strconv"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

const canonicalRoom = "https://telemost.yandex.ru/j/"

var (
	ErrRoom         = wire.ErrRoom
	ErrKey          = wire.ErrKey
	ErrPeer         = wire.ErrPeer
	ErrLocalAddress = errors.New("telemost: a numeric loopback address is required")
)

// RoomURL accepts a Telemost invite URL or a numeric room ID. It never follows
// redirects or accepts arbitrary signaling servers from an imported profile.
func RoomURL(input string) (string, error) {
	return wire.RoomURL(input)
}

type Profile struct {
	Room     string
	KeyHex   string
	ClientID string
}

func (p Profile) validated() (Profile, error) {
	valid, err := wire.Profile(p).Validate()
	return Profile(valid), err
}

func loopback(address string, allowZero bool) (string, int, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", 0, ErrLocalAddress
	}
	ip, ipErr := netip.ParseAddr(host)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if ipErr != nil || !ip.IsLoopback() || ip.Zone() != "" || portErr != nil || (!allowZero && n == 0) {
		return "", 0, ErrLocalAddress
	}
	return ip.String(), int(n), nil
}
