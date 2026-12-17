//go:build linux

package telemostbridge

import (
	"errors"
	"fmt"
	"sync/atomic"

	olcmobile "github.com/openlibrecommunity/olcrtc/mobile"
	"golang.org/x/sys/unix"
)

// Reuse OrcheRoute's existing direct egress rule for this process only.
// No routing tables, state files, interfaces or other sockets are modified.
const splitDirectMark = 0x5351

type splitRouteMarker struct {
	tcp, udp atomic.Bool
}

func (m *splitRouteMarker) Protect(fd int) bool {
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK, splitDirectMark); err != nil {
		return false
	}
	if typ, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_TYPE); err == nil {
		switch typ {
		case unix.SOCK_STREAM:
			if m.tcp.CompareAndSwap(false, true) {
				fmt.Println("TELEMOST_STAND direct_tcp_marked")
			}
		case unix.SOCK_DGRAM:
			if m.udp.CompareAndSwap(false, true) {
				fmt.Println("TELEMOST_STAND direct_udp_marked")
			}
		}
	}
	return true
}

func splitDirectEgress() (func(), error) {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, errors.New("test route: could not open verification socket")
	}
	defer unix.Close(fd)
	if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_MARK, splitDirectMark); err != nil {
		return nil, errors.New("test route: direct marking is unavailable")
	}
	// SetProtector affects only this disposable test process. Using the zero
	// Runtime avoids changing olcRTC's buffering defaults for the test.
	var process olcmobile.Runtime
	process.SetProtector(&splitRouteMarker{})
	return func() { process.SetProtector(nil) }, nil
}
