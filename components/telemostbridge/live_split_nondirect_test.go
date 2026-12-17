//go:build !linux

package telemostbridge

import "errors"

func splitDirectEgress() (func(), error) {
	return nil, errors.New("direct egress marking is only available to the isolated Linux test receiver")
}
