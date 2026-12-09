package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	linkPoll       = time.Second
	recoveryWindow = 20 * time.Second
)

var errRecoveryTimeout = errors.New("peer did not respond during recovery")

type linkState struct {
	mu      sync.Mutex
	online  bool
	changed chan struct{}
}

func newLinkState() *linkState {
	return &linkState{online: true, changed: make(chan struct{})}
}

func (l *linkState) snapshot() (bool, <-chan struct{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.online, l.changed
}

func (l *linkState) update(online bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.online == online {
		return false
	}
	l.online = online
	close(l.changed)
	l.changed = make(chan struct{})
	return true
}

// watch reports a failure after two missed probes. It keeps both the socket
// and tunnel keys alive while the peers try to resume their original path.
func (l *linkState) watch(ctx context.Context, check func(context.Context) error, poll, limit time.Duration, report func(bool)) error {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	var firstFailure time.Time
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		if err := check(ctx); ctx.Err() != nil {
			return ctx.Err()
		} else if err == nil {
			firstFailure = time.Time{}
			if l.update(true) {
				report(true)
			}
		} else if firstFailure.IsZero() {
			firstFailure = time.Now()
		} else {
			if l.update(false) {
				report(false)
			}
			if time.Since(firstFailure) >= limit {
				return errRecoveryTimeout
			}
		}
	}
}

// runRecoverableViewer leaves a healthy viewer exit alone. A running viewer is
// restarted only after a confirmed interruption, using the existing tunnel.
func runRecoverableViewer(ctx context.Context, link *linkState, check, launch func(context.Context) error) error {
	for ctx.Err() == nil {
		online, changed := link.snapshot()
		if !online {
			select {
			case <-changed:
				continue
			case <-ctx.Done():
				return nil
			}
		}
		viewer, stop := context.WithCancel(ctx)
		result := make(chan error, 1)
		go func() { result <- launch(viewer) }()
		select {
		case <-ctx.Done():
			stop()
			<-result
			return nil
		case <-changed:
			stop()
			<-result
		case err := <-result:
			stop()
			if ctx.Err() != nil {
				return nil
			}
			if check(ctx) == nil {
				return err
			}
			// A viewer can exit before the second scheduled probe fails.
			if err := waitForPeer(ctx, check); err != nil {
				return err
			}
		}
	}
	return nil
}

func waitForPeer(ctx context.Context, check func(context.Context) error) error {
	wait, cancel := context.WithTimeout(ctx, recoveryWindow)
	defer cancel()
	ticker := time.NewTicker(linkPoll)
	defer ticker.Stop()
	for {
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errRecoveryTimeout
		case <-ticker.C:
			if check(wait) == nil {
				return nil
			}
		}
	}
}
