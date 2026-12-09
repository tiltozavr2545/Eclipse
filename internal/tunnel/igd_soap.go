package tunnel

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// igdService addresses one WANIPConnection control point on a gateway.
type igdService struct {
	control string
	service string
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
		Transport:     &http.Transport{Proxy: nil, DisableCompression: true},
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
func (g igdService) mapUDP(ctx context.Context, local netip.Addr, port uint16) (netip.AddrPort, func(), error) {
	ip := local.Unmap()
	if !ip.Is4() || !ip.IsPrivate() || port == 0 {
		return netip.AddrPort{}, nil, fmt.Errorf("igd: expected a private IPv4 address and UDP port")
	}
	reply, err := g.call(ctx, "GetExternalIPAddress",
		`<u:GetExternalIPAddress xmlns:u="`+g.service+`"></u:GetExternalIPAddress>`)
	if err != nil {
		return netip.AddrPort{}, nil, fmt.Errorf("igd: GetExternalIPAddress: %w", err)
	}
	var res extIPResponse
	if err := xml.Unmarshal(reply, &res); err != nil {
		return netip.AddrPort{}, nil, fmt.Errorf("igd: decode GetExternalIPAddress: %w", err)
	}
	ext, err := netip.ParseAddr(strings.TrimSpace(res.ExternalIPAddress))
	if err != nil || !ext.Is4() {
		return netip.AddrPort{}, nil, fmt.Errorf("igd: invalid external address %q", res.ExternalIPAddress)
	}
	if !publicAddress(ext) {
		return netip.AddrPort{}, nil, ErrGatewayNotPublic
	}
	del := fmt.Sprintf(`<u:DeletePortMapping xmlns:u="%[1]s"><NewRemoteHost></NewRemoteHost>`+
		`<NewExternalPort>%[2]d</NewExternalPort><NewProtocol>UDP</NewProtocol></u:DeletePortMapping>`, g.service, port)
	add := fmt.Sprintf(`<u:AddPortMapping xmlns:u="%[1]s"><NewRemoteHost></NewRemoteHost>`+
		`<NewExternalPort>%[2]d</NewExternalPort><NewProtocol>UDP</NewProtocol><NewInternalPort>%[2]d</NewInternalPort>`+
		`<NewInternalClient>%[3]s</NewInternalClient><NewEnabled>1</NewEnabled>`+
		`<NewPortMappingDescription>Eclipse</NewPortMappingDescription><NewLeaseDuration>7200</NewLeaseDuration></u:AddPortMapping>`,
		g.service, port, ip)
	if _, err := g.call(ctx, "AddPortMapping", add); err != nil {
		return netip.AddrPort{}, nil, fmt.Errorf("igd: AddPortMapping: %w", err)
	}
	cleanup := func() {
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = g.call(cctx, "DeletePortMapping", del)
	}
	return netip.AddrPortFrom(ext, port), cleanup, nil
}
