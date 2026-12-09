package tunnel

import (
	"errors"
	"net"
	"net/netip"
	"sync"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
)

// errPortMismatch is returned when Open is asked for a specific port that the
// prebound socket does not actually use.
var errPortMismatch = errors.New("tunnel: requested port does not match prebound socket")

// DirectBind adapts a caller-owned, prebound IPv4 UDP connection to the
// amneziawg-go conn.Bind interface. It never creates sockets: Open adopts the
// existing *net.UDPConn exactly once, letting the caller control the local
// port or share the socket with NAT-traversal helpers.
type DirectBind struct {
	mu     sync.Mutex
	udp    *net.UDPConn
	opened bool
}

// NewDirectBind returns a DirectBind backed by the given prebound IPv4 UDP
// connection. Ownership of the socket transfers to the bind: after Open it is
// closed by DirectBind, while Close before Open is a harmless no-op.
func NewDirectBind(udp *net.UDPConn) *DirectBind {
	return &DirectBind{udp: udp}
}

// Open adopts the prebound connection once and reports its actual local port.
// The requested port may be zero (any) or must equal the socket's real port.
// The socket is captured in the returned receive closure; closing the bind
// (or the socket) unblocks that closure.
func (b *DirectBind) Open(requested uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.opened {
		return nil, 0, errors.New("tunnel: DirectBind already opened")
	}
	if b.udp == nil {
		return nil, 0, net.ErrClosed
	}

	localPort := uint16(b.udp.LocalAddr().(*net.UDPAddr).Port)
	if requested != 0 && requested != localPort {
		return nil, 0, errPortMismatch
	}

	udp := b.udp
	b.opened = true

	// Capture the socket in the closure; Close nils b.udp, but this
	// closure keeps reading until the socket itself is closed.
	rf := func(bufs [][]byte, sizes []int, ep []conn.Endpoint) (int, error) {
		n, src, err := udp.ReadFromUDPAddrPort(bufs[0])
		if err != nil {
			return 0, err
		}
		sizes[0] = n
		ep[0] = &conn.StdNetEndpoint{AddrPort: src}
		return 1, nil
	}

	return []conn.ReceiveFunc{rf}, localPort, nil
}

// Close shuts down the adopted socket, unblocking any pending receive. If
// Close runs before Open it is a no-op, which AWG does during shutdown.
func (b *DirectBind) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.opened || b.udp == nil {
		return nil
	}
	udp := b.udp
	b.udp = nil
	b.opened = false
	return udp.Close()
}

// BatchSize reports one receive func: DirectBind owns a single socket.
func (b *DirectBind) BatchSize() int { return 1 }

// SetMark rejects any nonzero firewall mark; DirectBind never touches
// socket options on a caller-owned socket.
func (b *DirectBind) SetMark(mark uint32) error {
	if mark != 0 {
		return errors.New("tunnel: nonzero mark rejected")
	}
	return nil
}

// Send writes the first buffer to the endpoint using WriteToUDPAddrPort.
func (b *DirectBind) Send(bufs [][]byte, ep conn.Endpoint) error {
	if len(bufs) == 0 {
		return nil
	}
	std, ok := ep.(*conn.StdNetEndpoint)
	if !ok {
		return errors.New("tunnel: unsupported endpoint type")
	}

	b.mu.Lock()
	udp := b.udp
	b.mu.Unlock()
	if udp == nil {
		return net.ErrClosed
	}

	if _, err := udp.WriteToUDPAddrPort(bufs[0], std.AddrPort); err != nil {
		return err
	}
	return nil
}

// ParseEndpoint parses "host:port" into a StdNetEndpoint.
func (b *DirectBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	addr, err := netip.ParseAddrPort(s)
	if err != nil {
		return nil, err
	}
	return &conn.StdNetEndpoint{AddrPort: addr}, nil
}
