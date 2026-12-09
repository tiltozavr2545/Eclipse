package tunnel

import (
	"context"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

func ipv4Gateway(ctx context.Context, interfaceIndex int) (netip.Addr, error) {
	if err := ctx.Err(); err != nil {
		return netip.Addr{}, err
	}
	rib, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return netip.Addr{}, err
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return netip.Addr{}, err
	}
	for _, message := range messages {
		entry, ok := message.(*route.RouteMessage)
		if !ok || entry.Index != interfaceIndex || entry.Flags&(syscall.RTF_UP|syscall.RTF_GATEWAY) != syscall.RTF_UP|syscall.RTF_GATEWAY || len(entry.Addrs) <= syscall.RTAX_GATEWAY {
			continue
		}
		destination, ok := entry.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		if !ok || destination.IP != [4]byte{} {
			continue
		}
		gateway, ok := entry.Addrs[syscall.RTAX_GATEWAY].(*route.Inet4Addr)
		if ok && gateway.IP != [4]byte{} {
			return netip.AddrFrom4(gateway.IP), nil
		}
	}
	return netip.Addr{}, errIPv4Gateway
}
