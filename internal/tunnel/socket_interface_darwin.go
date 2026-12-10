package tunnel

import (
	"context"

	"golang.org/x/sys/unix"
)

func ipv6InterfaceIndex(_ context.Context, index int) (int, error) { return index, nil }

func setSocketInterface(fd uintptr, index int, ipv6, multicast bool) error {
	if ipv6 {
		return unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_BOUND_IF, index)
	}
	if err := unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, index); err != nil {
		return err
	}
	if multicast {
		request := unix.IPMreqn{Ifindex: int32(index)}
		return unix.SetsockoptIPMreqn(int(fd), unix.IPPROTO_IP, unix.IP_MULTICAST_IF, &request)
	}
	return nil
}
