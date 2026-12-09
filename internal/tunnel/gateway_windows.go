package tunnel

import (
	"context"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ipv4Gateway(ctx context.Context, interfaceIndex int) (netip.Addr, error) {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_UNICAST |
		windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
	size := uint32(15 * 1024)
	for range 3 {
		if err := ctx.Err(); err != nil {
			return netip.Addr{}, err
		}
		buffer := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return netip.Addr{}, err
		}
		for adapter := first; adapter != nil; adapter = adapter.Next {
			if int(adapter.IfIndex) != interfaceIndex {
				continue
			}
			for gateway := adapter.FirstGatewayAddress; gateway != nil; gateway = gateway.Next {
				ip, ok := netip.AddrFromSlice(gateway.Address.IP())
				if ok && ip.Unmap().Is4() && !ip.IsUnspecified() {
					return ip.Unmap(), nil
				}
			}
			break
		}
		break
	}
	return netip.Addr{}, errIPv4Gateway
}
