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

// InviteLine joins the signaling origin and the one-time code into the single
// shareable line that hosts print and guests paste.
func InviteLine(origin, code string) string { return origin + " " + code }

// ParseInviteLine splits a combined invitation line into the signaling origin
// and the one-time code. The line contains exactly one ASCII space between
// non-empty parts, and the code uses the strict base64url encoding of the
// one-time code. Origin syntax is validated later by New.
func ParseInviteLine(line string) (origin, code string, err error) {
	line = strings.TrimSpace(line)
	if strings.Count(line, " ") != 1 {
		return "", "", errors.New("invitation line must contain exactly one ASCII space")
	}
	parts := strings.SplitN(line, " ", 2)
	origin, code = parts[0], parts[1]
	if origin == "" || !opaque(code) {
		return "", "", errors.New("invalid invitation line")
	}
	return origin, code, nil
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
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return HostSession{}, err
	}
	return c.CreateWithKey(ctx, address, key.PublicKey())
}

// CreateWithKey announces a session on the signaling origin using a caller
// supplied X25519 public key. The key is serialized as strict standard
// base64 of its 32 public bytes.
func (c *Client) CreateWithKey(ctx context.Context, address string, key *ecdh.PublicKey) (HostSession, error) {
	if !streamAddress(address) {
		return HostSession{}, errors.New("stream address must be a private or loopback IPv4")
	}
	publicKey, err := publicKeyString(key)
	if err != nil {
		return HostSession{}, err
	}
	var session HostSession
	err = c.request(ctx, http.MethodPost, "/sessions", "", map[string]string{
		"public_key": publicKey, "stream_address": address,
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
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return GuestSession{}, err
	}
	return c.JoinWithKey(ctx, code, key.PublicKey())
}

// JoinWithKey redeems a one-time invitation code on the signaling origin
// using a caller supplied X25519 public key. The key is serialized as
// strict standard base64 of its 32 public bytes.
func (c *Client) JoinWithKey(ctx context.Context, code string, key *ecdh.PublicKey) (GuestSession, error) {
	if !opaque(code) {
		return GuestSession{}, errors.New("invalid invitation code")
	}
	publicKey, err := publicKeyString(key)
	if err != nil {
		return GuestSession{}, err
	}
	var session GuestSession
	if err := c.request(ctx, http.MethodPost, "/invitations/redeem", "", map[string]string{
		"public_key": publicKey, "invitation_code": code,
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

// publicKeyString validates that the key is an X25519 key and serializes
// only its 32 public bytes as strict standard base64.
func publicKeyString(key *ecdh.PublicKey) (string, error) {
	if key == nil || key.Curve() != ecdh.X25519() {
		return "", errors.New("an X25519 public key is required")
	}
	return base64.StdEncoding.EncodeToString(key.Bytes()), nil
}

func opaque(value string) bool {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(value)
	return err == nil && len(raw) == 32 && base64.RawURLEncoding.EncodeToString(raw) == value
}

func streamAddress(value string) bool {
	addr, err := netip.ParseAddr(value)
	return err == nil && addr.Is4() && (addr.IsPrivate() || addr.IsLoopback())
}
