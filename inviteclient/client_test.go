package inviteclient

import (
	"context"
	"net/http/httptest"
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
	guest, err := client.Join(ctx, host.Code)
	if err != nil {
		t.Fatal(err)
	}
	if guest.Address != "192.168.10.24" || guest.ID != host.ID {
		t.Fatalf("wrong guest target: %q", guest.Address)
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
