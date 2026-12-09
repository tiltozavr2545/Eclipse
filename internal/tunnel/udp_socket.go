package tunnel

import (
	"errors"
	"net"
	"runtime"
	"syscall"
)

// Socket buffer targets for streaming: 2 MiB receive, 512 KiB send.
const (
	udpRcvTarget = 2 << 20
	udpSndTarget = 512 << 10
	udpBufFloor  = 64 << 10 // moderate fallback floor
)

// tuneUDP requests larger socket buffers without changing OS network settings.
func tuneUDP(socket *net.UDPConn) {
	bestEffortBuf(socket.SetReadBuffer, udpRcvTarget)
	bestEffortBuf(socket.SetWriteBuffer, udpSndTarget)
}

func bestEffortBuf(set func(int) error, want int) {
	for size := want; size >= udpBufFloor; size /= 2 {
		if set(size) == nil {
			return
		}
	}
}

// isTransientUDP reports whether err is a retryable datagram delivery
// error: local buffer exhaustion, peer not listening, or a Windows
// connection reset on a previously connected socket. No string matching.
func isTransientUDP(err error) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	switch errno {
	case syscall.ENOBUFS, syscall.ECONNREFUSED:
		return true
	}
	// WSAECONNRESET (10054) is Windows-only; guard by GOOS so the
	// numeric literal never collides with a POSIX errno meaning.
	if runtime.GOOS == "windows" {
		switch errno {
		case 10054, 10055, 10061: // WSAECONNRESET, WSAENOBUFS, WSAECONNREFUSED
			return true
		}
	}
	return false
}
