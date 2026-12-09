package tunnel

import (
	"context"
	"io"
	"net"
	"sync"
	"time"
)

type closeWriter interface{ CloseWrite() error }

const bridgeDialTimeout = 5 * time.Second

// bridgeTCP proxies connections accepted on listener to remote connections
// created by dial. It returns nil on context cancellation, closing the
// listener and all live connections so copies unblock. Each dial is bounded
// by bridgeDialTimeout. No global state is touched.
func bridgeTCP(ctx context.Context, listener net.Listener, dial func(context.Context) (net.Conn, error)) error {
	bridgeCtx, cancel := context.WithCancel(ctx)
	stopListener := context.AfterFunc(bridgeCtx, func() { _ = listener.Close() })
	var wg sync.WaitGroup
	defer func() {
		cancel()
		stopListener()
		_ = listener.Close()
		wg.Wait()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if bridgeCtx.Err() != nil {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer conn.Close()
			stopConn := context.AfterFunc(bridgeCtx, func() { _ = conn.Close() })
			defer stopConn()

			dialCtx, dialCancel := context.WithTimeout(bridgeCtx, bridgeDialTimeout)
			remote, err := dial(dialCtx)
			dialCancel()
			if err != nil {
				return
			}
			defer remote.Close()
			stopRemote := context.AfterFunc(bridgeCtx, func() { _ = remote.Close() })
			defer stopRemote()

			var copyWG sync.WaitGroup
			copyWG.Add(2)
			go func() { defer copyWG.Done(); copyHalf(conn, remote) }()
			go func() { defer copyWG.Done(); copyHalf(remote, conn) }()
			copyWG.Wait()
		}()
	}
}

// copyHalf streams src into dst and half-closes dst when done, if supported.
func copyHalf(dst, src net.Conn) {
	_, _ = io.Copy(dst, src)
	if cw, ok := dst.(closeWriter); ok {
		_ = cw.CloseWrite()
	}
}
