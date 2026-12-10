package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	igdMulticastAddr = "239.255.255.250:1900"
	igdMaxXMLSize    = 64 << 10 // 64 KiB cap on description documents
	igdSSDPTimeout   = 2 * time.Second
)

// discoverIGD sends an SSDP M-SEARCH from the given local IPv4 address and
// returns the first WANIPConnection/WANPPPConnection :1/:2 service advertised
// by a gateway on the private network. No network activity happens at init;
// all I/O is confined to this call and is cancelled with ctx.
func discoverIGD(ctx context.Context, local netip.Prefix, interfaceIndex int) (igdService, error) {
	if !local.IsValid() || !local.Addr().Is4() {
		return igdService{}, errors.New("igd: local address must be a valid IPv4 address")
	}
	raddr, err := net.ResolveUDPAddr("udp4", igdMulticastAddr)
	if err != nil {
		return igdService{}, fmt.Errorf("igd: resolve multicast: %w", err)
	}
	conn, err := listenInterfaceUDP(ctx, netip.AddrPortFrom(local.Addr(), 0), interfaceIndex, true)
	if err != nil {
		return igdService{}, fmt.Errorf("igd: bind discovery socket: %w", err)
	}
	defer conn.Close()
	dialer := net.Dialer{
		LocalAddr: net.TCPAddrFromAddrPort(netip.AddrPortFrom(local.Addr(), 0)),
		Control:   interfaceControl(interfaceIndex, false, false),
	}
	if err := conn.SetDeadline(time.Now().Add(igdSSDPTimeout)); err != nil {
		return igdService{}, err
	}
	// Abort reads when the caller cancels.
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	req := "M-SEARCH * HTTP/1.1\r\n" +
		"Host: " + igdMulticastAddr + "\r\n" +
		"ST: ssdp:all\r\n" +
		"MAN: \"ssdp:discover\"\r\n" +
		"MX: 2\r\n\r\n"
	if _, err := conn.WriteToUDP([]byte(req), raddr); err != nil {
		return igdService{}, fmt.Errorf("igd: send M-SEARCH: %w", err)
	}

	buf := make([]byte, 4096)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return igdService{}, ctx.Err()
			}
			return igdService{}, fmt.Errorf("igd: read response: %w", err)
		}
		svc, err := parseIGDResponse(ctx, buf[:n], from, local, dialer.DialContext)
		if err == nil {
			return svc, nil
		}
		// Unusable advertisement; keep listening until the 2s deadline.
	}
}

// parseIGDResponse validates an SSDP response: 200 OK status, RFC1918 IPv4
// source on the private network, and a LOCATION header pointing at an HTTP
// URL whose literal host equals the source address. No redirects, proxies,
// credentials or cross-host resolution are allowed.
func parseIGDResponse(ctx context.Context, resp []byte, from *net.UDPAddr, local netip.Prefix, dial dialContext) (igdService, error) {
	src := from.AddrPort().Addr().Unmap()
	if !src.Is4() || !src.IsPrivate() || !local.Contains(src) {
		return igdService{}, errors.New("igd: source is outside the local subnet")
	}
	response, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(resp)), nil)
	if err != nil {
		return igdService{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Location") == "" {
		return igdService{}, errors.New("igd: invalid SSDP response")
	}
	return fetchIGDDescription(ctx, response.Header.Get("Location"), src, dial)
}

// fetchIGDDescription GETs the device description and searches the XML tree
// for a WANIPConnection or WANPPPConnection service of version 1 or 2.
func fetchIGDDescription(ctx context.Context, location string, src netip.Addr, dial dialContext) (igdService, error) {
	u, err := url.Parse(location)
	if err != nil {
		return igdService{}, fmt.Errorf("igd: bad LOCATION %q: %w", location, err)
	}
	// Plain HTTP(S), no credentials, and the literal host must equal the source.
	if u.Scheme != "http" || u.User != nil || u.Fragment != "" {
		return igdService{}, errors.New("igd: LOCATION is not a plain HTTP URL")
	}
	host, err := netip.ParseAddr(u.Hostname())
	if err != nil || !host.Is4() || host != src {
		return igdService{}, fmt.Errorf("igd: LOCATION host %q is not the source %v", u.Hostname(), src)
	}

	// No proxy, no redirects.
	client := &http.Client{
		Transport: &http.Transport{DialContext: dial},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("igd: redirects are not allowed")
		},
	}
	ctx, cancel := context.WithTimeout(ctx, igdSSDPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return igdService{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return igdService{}, fmt.Errorf("igd: fetch %s: %w", u, err)
	}
	defer resp.Body.Close()
	defer client.CloseIdleConnections()
	if resp.StatusCode != http.StatusOK {
		return igdService{}, fmt.Errorf("igd: fetch %s: status %d", u, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, igdMaxXMLSize+1))
	if err != nil || len(data) > igdMaxXMLSize {
		return igdService{}, errors.New("igd: invalid device description size")
	}
	var description struct {
		Device igdDevice `xml:"device"`
	}
	if err := xml.Unmarshal(data, &description); err != nil {
		return igdService{}, fmt.Errorf("igd: decode device description: %w", err)
	}
	if service, ok := description.Device.wanService(u); ok {
		service.dial = dial
		return service, nil
	}
	return igdService{}, fmt.Errorf("igd: no WAN connection service in %s", u)
}

// isWANService reports whether st is WANIPConnection or WANPPPConnection v1/v2.
func isWANService(st string) bool {
	switch st {
	case "urn:schemas-upnp-org:service:WANIPConnection:1",
		"urn:schemas-upnp-org:service:WANIPConnection:2",
		"urn:schemas-upnp-org:service:WANPPPConnection:1",
		"urn:schemas-upnp-org:service:WANPPPConnection:2":
		return true
	}
	return false
}

// resolveSameOrigin resolves controlURL against base, allowing only relative
// references that stay on the base origin.
func resolveSameOrigin(base *url.URL, control string) (string, error) {
	ref, err := url.Parse(control)
	if err != nil || strings.TrimSpace(control) == "" {
		return "", errors.New("igd: invalid control URL")
	}
	abs := base.ResolveReference(ref)
	if abs.Scheme != base.Scheme || abs.Host != base.Host || abs.User != nil || abs.Fragment != "" {
		return "", errors.New("igd: controlURL is not same-origin")
	}
	return abs.String(), nil
}

type igdDevice struct {
	Services []struct {
		Type string `xml:"serviceType"`
		URL  string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []igdDevice `xml:"deviceList>device"`
}

func (d igdDevice) wanService(base *url.URL) (igdService, bool) {
	for _, service := range d.Services {
		if isWANService(service.Type) {
			if control, err := resolveSameOrigin(base, service.URL); err == nil {
				return igdService{control: control, service: service.Type}, true
			}
		}
	}
	for _, child := range d.Devices {
		if service, ok := child.wanService(base); ok {
			return service, true
		}
	}
	return igdService{}, false
}
