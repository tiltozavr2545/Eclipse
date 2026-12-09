//go:build !darwin && !windows

package tunnel

import (
	"context"
	"net/netip"
)

func ipv4Gateway(context.Context, int) (netip.Addr, error) {
	return netip.Addr{}, errIPv4Gateway
}
