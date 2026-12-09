package tunnel

import "errors"

var (
	ErrNoHostEndpoint    = errors.New("no public UDP endpoint")
	ErrGatewayNotPublic  = errors.New("gateway reported a non-public IPv4 address")
	ErrInvitationExpired = errors.New("invitation expired while waiting for the guest")
	ErrNoPath            = errors.New("no invitation endpoint responded to the UDP probe")
	ErrTunnelProbe       = errors.New("encrypted peer probe failed")
)
