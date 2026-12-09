package inviteclient

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/tiltozavr2545/Eclipse/signaling"
)

func validIPv4Endpoint(ap netip.AddrPort) bool {
	return ap.Addr().Is4() && ap.Port() != 0 &&
		(ap.Addr().IsGlobalUnicast() || ap.Addr().IsLoopback())
}

// Rendezvous publishes the local endpoint for peer id, then polls until the
// peer exposes exactly one valid IPv4 unicast candidate and returns its key.
func (c *Client) Rendezvous(ctx context.Context, id, token string, endpoint netip.AddrPort) ([32]byte, netip.AddrPort, error) {
	var zero [32]byte
	if !validIPv4Endpoint(endpoint) {
		return zero, netip.AddrPort{}, errors.New("invalid local endpoint")
	}
	pubCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if err := c.PublishCandidates(pubCtx, id, token, signaling.CandidateSet{
		Generation: 1, Endpoints: []netip.AddrPort{endpoint},
	}); err != nil {
		return zero, netip.AddrPort{}, err
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		set, err := c.ReadCandidates(pubCtx, id, token)
		if err != nil {
			return zero, netip.AddrPort{}, err
		}
		if len(set.Endpoints) != 0 {
			if len(set.Endpoints) != 1 || !validIPv4Endpoint(set.Endpoints[0]) {
				return zero, netip.AddrPort{}, errors.New("invalid peer endpoint")
			}
			key, err := c.PeerPublicKey(pubCtx, id, token)
			if err != nil {
				return zero, netip.AddrPort{}, err
			}
			return [32]byte(key), set.Endpoints[0], nil
		}
		select {
		case <-pubCtx.Done():
			return zero, netip.AddrPort{}, pubCtx.Err()
		case <-ticker.C:
		}
	}
}
