package signaling

import (
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func publicKey(firstByte byte) string {
	var key [32]byte
	key[0] = firstByte
	return base64.StdEncoding.EncodeToString(key[:])
}

func TestSessionLifecycle(t *testing.T) {
	store, err := NewStore(time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"garbage", strings.Repeat("A", 44), publicKey(0), publicKey(1) + "\n"} {
		if _, err := store.Create(invalid); !errors.Is(err, ErrInvalidKey) {
			t.Fatalf("invalid key: got %v", err)
		}
	}
	hostKey, guestKey := publicKey(1), publicKey(2)
	host, err := store.Create(hostKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, credential := range []string{host.SessionID, host.InvitationCode, host.HostToken} {
		raw, err := base64.RawURLEncoding.DecodeString(credential)
		if err != nil || len(raw) < 16 || strings.Contains(credential, "=") {
			t.Fatal("invalid opaque credential format")
		}
	}
	if peer, err := store.Peer(host.SessionID, host.HostToken); err != nil || peer != "" {
		t.Fatalf("host before redemption: got %q, %v", peer, err)
	}
	if _, err := store.Redeem(host.InvitationCode, hostKey); err == nil {
		t.Fatal("host key accepted as guest key")
	}
	guest, err := store.Redeem(host.InvitationCode, guestKey)
	if err != nil {
		t.Fatal(err)
	}
	if guest.SessionID != host.SessionID {
		t.Fatal("guest received the wrong session ID")
	}
	for _, tc := range []struct{ token, want string }{
		{host.HostToken, guestKey}, {guest.GuestToken, hostKey},
	} {
		if peer, err := store.Peer(host.SessionID, tc.token); err != nil || peer != tc.want {
			t.Fatalf("peer: got %q, %v; want %q", peer, err, tc.want)
		}
	}
	if _, err := store.Peer(host.SessionID, host.InvitationCode); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("invitation used as an access token: got %v", err)
	}
	if err := store.Close(host.SessionID, "invalid"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("unauthorized close: got %v", err)
	}
	if err := store.Close(host.SessionID, guest.GuestToken); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Peer(host.SessionID, host.HostToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("closed session remains readable: got %v", err)
	}
}

func TestSingleRedemptionUnderConcurrency(t *testing.T) {
	store, err := NewStore(time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	host, err := store.Create(publicKey(1))
	if err != nil {
		t.Fatal(err)
	}
	const attempts = 32
	start, results := make(chan struct{}), make(chan error, attempts)
	var callers sync.WaitGroup
	for i := 0; i < attempts; i++ {
		callers.Add(1)
		go func() {
			defer callers.Done()
			<-start
			_, err := store.Redeem(host.InvitationCode, publicKey(2))
			results <- err
		}()
	}
	close(start)
	callers.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, ErrInvitationUnavailable) {
			t.Fatalf("unexpected redemption failure: %v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected one successful redemption, got %d", successes)
	}
}

func TestExpiryAtDeadline(t *testing.T) {
	now := time.Unix(0, 0)
	store, err := NewStore(time.Minute, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	host, err := store.Create(publicKey(1))
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if _, err := store.Peer(host.SessionID, host.HostToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expired session remains readable: got %v", err)
	}
	if err := store.Close(host.SessionID, host.HostToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expired session remains authorized: got %v", err)
	}
	if _, err := store.Redeem(host.InvitationCode, publicKey(2)); !errors.Is(err, ErrInvitationUnavailable) {
		t.Fatalf("expired invitation remains redeemable: got %v", err)
	}
}
