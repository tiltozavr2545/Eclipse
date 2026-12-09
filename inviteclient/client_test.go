package inviteclient

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/tiltozavr2545/Eclipse/signaling"
)

func TestInviteAcrossTheHTTPAPI(t *testing.T) {
	store, err := signaling.NewStore(time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(signaling.NewHandler(store))
	t.Cleanup(server.Close)
	client, err := New(server.URL, false)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	host, err := client.Create(ctx, "192.168.10.24")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.PeerPublicKey(ctx, host.ID, host.Token); !errors.Is(err, ErrPeerPending) {
		t.Fatalf("peer before redemption: %v", err)
	}
	guest, err := client.Join(ctx, host.Code)
	if err != nil {
		t.Fatal(err)
	}
	if guest.Address != "192.168.10.24" || guest.ID != host.ID {
		t.Fatalf("wrong guest target: %q", guest.Address)
	}
	endpoint := netip.MustParseAddrPort("192.0.2.1:51820")
	if err := client.PublishCandidates(ctx, host.ID, host.Token, signaling.CandidateSet{
		Generation: 1, Endpoints: []netip.AddrPort{endpoint},
	}); err != nil {
		t.Fatal(err)
	}
	set, err := client.ReadCandidates(ctx, guest.ID, guest.Token)
	if err != nil || set.Generation != 1 || len(set.Endpoints) != 1 || set.Endpoints[0] != endpoint {
		t.Fatalf("unexpected peer candidates: %+v, %v", set, err)
	}
	if key, err := client.PeerPublicKey(ctx, guest.ID, guest.Token); err != nil || len(key) != 32 {
		t.Fatalf("unexpected peer key length %d: %v", len(key), err)
	}

	if _, err := client.Join(ctx, host.Code); err == nil {
		t.Fatal("redeemed invitation accepted twice")
	}
	if err := client.Close(ctx, host.ID, host.Token); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(ctx, guest.ID, guest.Token); err == nil {
		t.Fatal("closed session still accepts credentials")
	}
}

func TestOriginValidation(t *testing.T) {
	for _, origin := range []string{
		"http://192.168.10.24:8080", "http://example.test", "https://x:y@example.test",
		"https://example.test/path", "https://example.test/?",
	} {
		if _, err := New(origin, false); err == nil {
			t.Errorf("unapproved origin accepted: %s", origin)
		}
	}
	if _, err := New("http://192.168.10.24:8080", true); err != nil {
		t.Fatal(err)
	}
	if _, err := New("http://203.0.113.24:8080", true); err == nil {
		t.Fatal("public HTTP accepted in LAN mode")
	}
}
