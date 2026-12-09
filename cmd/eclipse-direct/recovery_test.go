package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestViewerRestartsAfterRecoveryAndStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	link := newLinkState()
	started := make(chan struct{}, 2)
	stopped := make(chan struct{}, 2)
	done := make(chan error, 1)
	go func() {
		done <- runRecoverableViewer(ctx, link, func(context.Context) error { return nil }, func(ctx context.Context) error {
			started <- struct{}{}
			<-ctx.Done()
			stopped <- struct{}{}
			return nil
		})
	}()
	wait := func(event <-chan struct{}, message string) {
		t.Helper()
		select {
		case <-event:
		case <-time.After(time.Second):
			t.Fatal(message)
		}
	}
	wait(started, "viewer did not start")
	link.update(false)
	wait(stopped, "viewer did not stop for link recovery")
	select {
	case <-started:
		t.Fatal("viewer started before recovery")
	default:
	}
	link.update(true)
	wait(started, "viewer did not restart after recovery")
	cancel()
	wait(stopped, "viewer did not stop on cancellation")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("viewer supervision did not stop")
	}
}

func TestHealthyViewerFailureIsNotRetried(t *testing.T) {
	failure := errors.New("viewer failed")
	starts := 0
	err := runRecoverableViewer(t.Context(), newLinkState(), func(context.Context) error { return nil }, func(context.Context) error {
		starts++
		return failure
	})
	if !errors.Is(err, failure) || starts != 1 {
		t.Fatalf("healthy viewer failed with %v after %d starts", err, starts)
	}
}

func TestLinkWatchTimesOutAfterReportingFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	var events []bool
	failure := errors.New("no route")
	err := newLinkState().watch(ctx, func(context.Context) error { return failure }, 5*time.Millisecond, 20*time.Millisecond, func(online bool) {
		events = append(events, online)
	})
	if !errors.Is(err, errRecoveryTimeout) || len(events) != 1 || events[0] {
		t.Fatalf("link watch returned %v with events %v", err, events)
	}
}
