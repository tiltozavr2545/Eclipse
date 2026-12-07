package signaling

import (
	"net/netip"
	"testing"
	"time"
)

func TestCandidateSetsAreIndependent(t *testing.T) {
	store, err := NewStore(time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	host, err := store.Create(publicKey(1))
	if err != nil {
		t.Fatal(err)
	}
	guest, err := store.Redeem(host.InvitationCode, publicKey(2))
	if err != nil {
		t.Fatal(err)
	}
	original := netip.MustParseAddrPort("192.0.2.10:51820")
	other := netip.MustParseAddrPort("192.0.2.20:51820")
	hostSet := CandidateSet{Generation: 1, Endpoints: []netip.AddrPort{original}}
	if err := store.PublishCandidates(host.SessionID, host.HostToken, hostSet); err != nil {
		t.Fatal(err)
	}
	hostSet.Endpoints[0] = other
	view, err := store.ReadCandidates(host.SessionID, guest.GuestToken)
	if err != nil || len(view.Endpoints) != 1 || view.Endpoints[0] != original {
		t.Fatalf("unexpected guest view: %+v, %v", view, err)
	}
	view.Endpoints[0] = other
	view, err = store.ReadCandidates(host.SessionID, guest.GuestToken)
	if err != nil || len(view.Endpoints) != 1 || view.Endpoints[0] != original {
		t.Fatalf("returned slice altered the store: %+v, %v", view, err)
	}
	view, err = store.ReadCandidates(host.SessionID, host.HostToken)
	if err != nil || view.Generation != 0 || len(view.Endpoints) != 0 {
		t.Fatalf("host sees candidates before guest publishes: %+v, %v", view, err)
	}
	if err := store.PublishCandidates(host.SessionID, host.HostToken, CandidateSet{Generation: 2}); err != nil {
		t.Fatal(err)
	}
	view, err = store.ReadCandidates(host.SessionID, guest.GuestToken)
	if err != nil || view.Generation != 2 || len(view.Endpoints) != 0 {
		t.Fatalf("host could not clear candidates: %+v, %v", view, err)
	}
}
