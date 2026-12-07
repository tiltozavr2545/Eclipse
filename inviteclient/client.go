package inviteclient

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	base string
	http *http.Client
}

type HostSession struct {
	ID    string `json:"session_id"`
	Code  string `json:"invitation_code"`
	Token string `json:"host_token"`
}

type GuestSession struct {
	ID      string `json:"session_id"`
	Token   string `json:"guest_token"`
	Address string `json:"stream_address"`
}

func New(base string, allowLAN bool) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
		u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" ||
		(u.Path != "" && u.Path != "/") {
		return nil, errors.New("invalid signaling origin")
	}
	if u.Scheme != "https" {
		addr, err := netip.ParseAddr(u.Hostname())
		if u.Scheme != "http" || err != nil || !addr.Is4() ||
			(!addr.IsLoopback() && !(allowLAN && addr.IsPrivate())) {
			return nil, errors.New("signaling requires HTTPS or explicitly enabled private LAN HTTP")
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if u.Scheme == "http" {
		transport.Proxy = nil
	}
	return &Client{
		base: strings.TrimSuffix(u.String(), "/"),
		http: &http.Client{
			Transport: transport,
			Timeout:   10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (c *Client) Create(ctx context.Context, address string) (HostSession, error) {
	if !streamAddress(address) {
		return HostSession{}, errors.New("stream address must be a private or loopback IPv4")
	}
	key, err := ephemeralKey()
	if err != nil {
		return HostSession{}, err
	}
	var session HostSession
	err = c.request(ctx, http.MethodPost, "/sessions", "", map[string]string{
		"public_key": key, "stream_address": address,
	}, http.StatusCreated, &session)
	if err != nil {
		return HostSession{}, err
	}
	if !opaque(session.ID) || !opaque(session.Code) || !opaque(session.Token) {
		return HostSession{}, errors.New("invalid host session response")
	}
	return session, nil
}

func (c *Client) Join(ctx context.Context, code string) (GuestSession, error) {
	if !opaque(code) {
		return GuestSession{}, errors.New("invalid invitation code")
	}
	key, err := ephemeralKey()
	if err != nil {
		return GuestSession{}, err
	}
	var session GuestSession
	if err := c.request(ctx, http.MethodPost, "/invitations/redeem", "", map[string]string{
		"public_key": key, "invitation_code": code,
	}, http.StatusOK, &session); err != nil {
		return GuestSession{}, err
	}
	if !opaque(session.ID) || !opaque(session.Token) || !streamAddress(session.Address) {
		return GuestSession{}, errors.New("invitation has no usable stream address")
	}
	return session, nil
}

func (c *Client) Close(ctx context.Context, id, token string) error {
	if !opaque(id) || !opaque(token) {
		return errors.New("invalid session credentials")
	}
	return c.request(ctx, http.MethodDelete, "/sessions/"+id, token, nil, http.StatusNoContent, nil)
}

func (c *Client) request(ctx context.Context, method, path, token string, body any, status int, out any) error {
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		input = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, input)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != status {
		return fmt.Errorf("signaling returned HTTP %d", resp.StatusCode)
	}
	if out != nil {
		const limit = 65536
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(data) > limit || json.Unmarshal(data, out) != nil {
			return errors.New("invalid signaling response")
		}
	}
	return nil
}

func ephemeralKey() (string, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func opaque(value string) bool {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(raw) == 32 && base64.RawURLEncoding.EncodeToString(raw) == value
}

func streamAddress(value string) bool {
	addr, err := netip.ParseAddr(value)
	return err == nil && addr.Is4() && (addr.IsPrivate() || addr.IsLoopback())
}
