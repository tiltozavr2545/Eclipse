package tunnel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDirectPathsKeepAdditionalAddressesOfBothFamilies(t *testing.T) {
	var candidates [2][]directCandidate
	addresses := []string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "2001:db8::1", "2001:db8::2"}
	for index, address := range addresses {
		ip := netip.MustParseAddr(address)
		family := 0
		if ip.Is6() {
			family = 1
		}
		candidates[family] = append(candidates[family], directCandidate{ip, index + 1})
	}
	host := &HostListeners{}
	defer host.Close()
	var tried []string
	bind := func(candidate directCandidate) (*net.UDPConn, error) {
		ip := candidate.address
		if candidate.interfaceIndex != slices.Index(addresses, ip.String())+1 {
			t.Fatalf("unexpected interface index for %v", ip)
		}
		tried = append(tried, ip.String())
		if ip == netip.MustParseAddr("192.0.2.1") {
			return nil, fmt.Errorf("local address unavailable")
		}
		return newLoopbackUDPConn(t), nil
	}
	host.addDirectPaths(&candidates, 3, bind)
	if len(host.paths) != 3 || !slices.Equal(tried, []string{"192.0.2.1", "192.0.2.2", "2001:db8::1", "192.0.2.3"}) {
		t.Fatalf("unexpected first candidates: %v", tried)
	}
	host.addDirectPaths(&candidates, maxEndpoints, bind)
	if len(host.paths) != 4 || tried[len(tried)-1] != "2001:db8::2" {
		t.Fatalf("remaining address not advertised: %v", tried)
	}
}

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
			requests := make(chan string, 4)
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
				case service + "#GetSpecificPortMappingEntry":
					fmt.Fprint(w, "<Envelope><Body><GetSpecificPortMappingEntryResponse><NewLeaseDuration>7200</NewLeaseDuration></GetSpecificPortMappingEntryResponse></Body></Envelope>")
				default:
					t.Errorf("unexpected router action %s", action)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer gateway.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			serviceClient := igdService{control: gateway.URL, service: service}
			endpoint, release, err := serviceClient.mapUDP(ctx, netip.MustParseAddr("192.168.1.23"), 45000, func() {})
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
			if len(requests) != 4 {
				t.Fatalf("expected discovery, add, lease query and delete requests, got %d", len(requests))
			}
		})
	}
}

func TestUPnPLeaseRetriesRenewalThenDeletes(t *testing.T) {
	const service = "urn:schemas-upnp-org:service:WANIPConnection:2"
	var adds atomic.Int32
	renewed := make(chan struct{}, 1)
	var deletes atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(strings.Trim(r.Header.Get("SOAPAction"), `"`), service+"#") {
		case "GetExternalIPAddress":
			fmt.Fprint(w, "<Envelope><Body><GetExternalIPAddressResponse><NewExternalIPAddress>203.0.113.5</NewExternalIPAddress></GetExternalIPAddressResponse></Body></Envelope>")
		case "AddPortMapping":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "<NewExternalPort>45000</NewExternalPort><NewProtocol>UDP</NewProtocol>") {
				t.Error("renewal changed the advertised mapping")
			}
			if adds.Add(1) == 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "GetSpecificPortMappingEntry":
			lease := 2
			if adds.Load() == 3 {
				lease = requestedLease
				renewed <- struct{}{}
			}
			fmt.Fprintf(w, "<Envelope><Body><GetSpecificPortMappingEntryResponse><NewLeaseDuration>%d</NewLeaseDuration></GetSpecificPortMappingEntryResponse></Body></Envelope>", lease)
		case "DeletePortMapping":
			deletes.Add(1)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer gateway.Close()
	igd := igdService{control: gateway.URL, service: service}
	_, release, err := igd.mapUDP(t.Context(), netip.MustParseAddr("192.168.1.23"), 45000, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	select {
	case <-renewed:
	case <-time.After(5 * time.Second):
		t.Fatal("UPnP lease was not renewed after a transient error")
	}
	release()
	if adds.Load() != 3 || deletes.Load() != 1 {
		t.Fatalf("unexpected request counts: add=%d delete=%d", adds.Load(), deletes.Load())
	}
}
