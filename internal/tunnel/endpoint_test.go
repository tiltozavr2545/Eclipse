package tunnel

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIPv6Invitation(t *testing.T) {
	endpoint := netip.MustParseAddrPort("[2001:db8::1]:45000")
	line, _, want, err := NewInvitation(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	body, ok := strings.CutPrefix(line, "eclipse2:")
	if !ok {
		t.Fatal("missing eclipse2 prefix")
	}
	got, err := ParsePeerCode(line)
	if err != nil || got.HostKey != want.HostKey || got.Secret != want.Secret || !slices.Equal(got.Endpoints, want.Endpoints) {
		t.Fatalf("IPv6 invitation round trip failed: %v", err)
	}
	for _, invalid := range []string{"eclipse2:", "eclipse1:" + body, line + "=", line[:len(line)-1]} {
		if _, err := ParsePeerCode(invalid); err == nil {
			t.Fatal("accepted an invalid invitation")
		}
	}
}

func TestMultipleInvitationEndpoints(t *testing.T) {
	ipv4 := netip.MustParseAddrPort("203.0.113.5:45000")
	ipv6 := netip.MustParseAddrPort("[2001:db8::1]:45001")
	line, _, want, err := NewInvitation(ipv4, ipv6)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParsePeerCode(line)
	if err != nil || got.HostKey != want.HostKey || got.Secret != want.Secret || !slices.Equal(got.Endpoints, want.Endpoints) {
		t.Fatalf("multi-endpoint invitation round trip failed: %v", err)
	}
	if _, _, _, err := NewInvitation(ipv4, ipv4); err == nil {
		t.Fatal("encoded duplicate endpoints")
	}
}

func TestUPnPTemporaryMapping(t *testing.T) {
	const service = "urn:schemas-upnp-org:service:WANIPConnection:1"
	for _, test := range []struct {
		external string
		mapped   bool
	}{
		{"203.0.113.5", true},
		{"100.64.1.2", false},
		{"192.168.1.9", false},
	} {
		t.Run(test.external, func(t *testing.T) {
			requests := make(chan string, 3)
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
				requests <- action
				switch action {
				case service + "#GetExternalIPAddress":
					fmt.Fprintf(w, "<Envelope><Body><GetExternalIPAddressResponse><NewExternalIPAddress>%s</NewExternalIPAddress></GetExternalIPAddressResponse></Body></Envelope>", test.external)
				case service + "#AddPortMapping":
					body, _ := io.ReadAll(r.Body)
					for _, want := range []string{"<NewProtocol>UDP</NewProtocol>", "<NewInternalClient>192.168.1.23</NewInternalClient>", "<NewLeaseDuration>7200</NewLeaseDuration>"} {
						if !strings.Contains(string(body), want) {
							t.Errorf("missing mapping field %s", want)
						}
					}
				case service + "#DeletePortMapping":
				default:
					t.Errorf("unexpected router action %s", action)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer gateway.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			serviceClient := igdService{control: gateway.URL, service: service}
			endpoint, release, err := serviceClient.mapUDP(ctx, netip.MustParseAddr("192.168.1.23"), 45000)
			if !test.mapped {
				if err == nil || len(requests) != 1 {
					t.Fatalf("non-public WAN address was mapped: %v", err)
				}
				return
			}
			if err != nil || endpoint != netip.MustParseAddrPort("203.0.113.5:45000") {
				t.Fatalf("mapping: %v, %v", endpoint, err)
			}
			release()
			if len(requests) != 3 {
				t.Fatalf("expected discovery, add and delete requests, got %d", len(requests))
			}
		})
	}
}
