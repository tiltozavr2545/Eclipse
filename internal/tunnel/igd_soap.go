package tunnel

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

type dialContext func(context.Context, string, string) (net.Conn, error)

// igdService addresses one WANIPConnection control point on a gateway.
type igdService struct {
	control string
	service string
	dial    dialContext
}

// call performs a SOAP 1.1 request and returns the raw response body.
func (g igdService) call(ctx context.Context, action, args string) ([]byte, error) {
	body := `<?xml version="1.0"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">` +
		`<s:Body>` + args + `</s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.control, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/xml")
	req.Header.Set("SOAPAction", `"`+g.service+`#`+action+`"`)
	client := &http.Client{
		Transport:     &http.Transport{DialContext: g.dial, DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	defer client.CloseIdleConnections()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("igd: %s: HTTP status %d", action, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	if len(data) > 64<<10 {
		return nil, fmt.Errorf("igd: oversized %s reply", action)
	}
	return data, err
}

type extIPResponse struct {
	XMLName           xml.Name
	ExternalIPAddress string `xml:"Body>GetExternalIPAddressResponse>NewExternalIPAddress"`
}

// mapUDP requests a UPnP UDP port mapping for local and returns a cleanup func.
func (g igdService) externalIPv4(ctx context.Context) (netip.Addr, error) {
	reply, err := g.call(ctx, "GetExternalIPAddress",
		`<u:GetExternalIPAddress xmlns:u="`+g.service+`"></u:GetExternalIPAddress>`)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("igd: GetExternalIPAddress: %w", err)
	}
	var res extIPResponse
	if err := xml.Unmarshal(reply, &res); err != nil {
		return netip.Addr{}, fmt.Errorf("igd: decode GetExternalIPAddress: %w", err)
	}
	ext, err := netip.ParseAddr(strings.TrimSpace(res.ExternalIPAddress))
	if err != nil || !ext.Is4() {
		return netip.Addr{}, fmt.Errorf("igd: invalid external address %q", res.ExternalIPAddress)
	}
	return ext, nil
}

func (g igdService) mapUDP(ctx context.Context, local netip.Addr, port uint16, endpointChanged func()) (netip.AddrPort, func(), error) {
	ip := local.Unmap()
	if !ip.Is4() || !ip.IsPrivate() || port == 0 {
		return netip.AddrPort{}, nil, fmt.Errorf("igd: expected a private IPv4 address and UDP port")
	}
	ext, err := g.externalIPv4(ctx)
	if err != nil {
		return netip.AddrPort{}, nil, err
	}
	if !publicAddress(ext) {
		return netip.AddrPort{}, nil, ErrGatewayNotPublic
	}
	endpoint := netip.AddrPortFrom(ext, port)
	mapping := fmt.Sprintf(`<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>UDP</NewProtocol>`, port)
	request := func(ctx context.Context, previous netip.AddrPort, lifetime uint32) (udpLease, error) {
		if lifetime == 0 {
			_, err := g.call(ctx, "DeletePortMapping", g.mappingAction("DeletePortMapping", mapping))
			return udpLease{}, err
		}
		args := mapping + fmt.Sprintf(`<NewInternalPort>%d</NewInternalPort><NewInternalClient>%s</NewInternalClient>`+
			`<NewEnabled>1</NewEnabled><NewPortMappingDescription>Eclipse</NewPortMappingDescription><NewLeaseDuration>%d</NewLeaseDuration>`,
			port, ip, lifetime)
		if _, err := g.call(ctx, "AddPortMapping", g.mappingAction("AddPortMapping", args)); err != nil {
			return udpLease{}, fmt.Errorf("igd: AddPortMapping: %w", err)
		}
		lease := g.mappingLifetime(ctx, mapping, time.Duration(lifetime)*time.Second)
		if previous.IsValid() {
			check, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
			defer cancel()
			if address, err := g.externalIPv4(check); err == nil {
				previous = netip.AddrPortFrom(address, port)
			}
		} else {
			previous = endpoint
		}
		return udpLease{previous, lease}, nil
	}
	lease, err := request(ctx, netip.AddrPort{}, requestedLease)
	if err != nil {
		return netip.AddrPort{}, nil, err
	}
	return endpoint, maintainLease(lease, request, endpointChanged), nil
}

func (g igdService) mappingAction(action, args string) string {
	return `<u:` + action + ` xmlns:u="` + g.service + `">` + args + `</u:` + action + `>`
}

func (g igdService) mappingLifetime(ctx context.Context, mapping string, requested time.Duration) time.Duration {
	const action = "GetSpecificPortMappingEntry"
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	reply, err := g.call(ctx, action, g.mappingAction(action, mapping))
	var status struct {
		Lease uint32 `xml:"Body>GetSpecificPortMappingEntryResponse>NewLeaseDuration"`
	}
	if err == nil && xml.Unmarshal(reply, &status) == nil && status.Lease != 0 {
		return min(requested, time.Duration(status.Lease)*time.Second)
	}
	// Some routers omit the duration or report it as permanent. Refresh early.
	return min(requested, 10*time.Minute)
}
