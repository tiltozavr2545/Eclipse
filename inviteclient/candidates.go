package inviteclient

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"

	"github.com/tiltozavr2545/Eclipse/signaling"
)

// ErrPeerPending means the guest has not redeemed the invitation yet.
var ErrPeerPending = errors.New("guest has not redeemed the invitation")

// PublishCandidates uploads a candidate set for the session.
func (c *Client) PublishCandidates(ctx context.Context, id, token string, set signaling.CandidateSet) error {
	if !opaque(id) || !opaque(token) {
		return fmt.Errorf("invalid session id or token")
	}
	return c.request(ctx, http.MethodPut, "/sessions/"+id+"/candidates", token, set, http.StatusNoContent, nil)
}

// ReadCandidates fetches the candidate set for the session.
func (c *Client) ReadCandidates(ctx context.Context, id, token string) (signaling.CandidateSet, error) {
	if !opaque(id) || !opaque(token) {
		return signaling.CandidateSet{}, fmt.Errorf("invalid session id or token")
	}
	var set signaling.CandidateSet
	if err := c.request(ctx, http.MethodGet, "/sessions/"+id+"/candidates", token, nil, http.StatusOK, &set); err != nil {
		return signaling.CandidateSet{}, err
	}
	return set, nil
}

// PeerPublicKey fetches the peer public key for the session.
// The response JSON field public_key must be strict std base64 decoding to
// exactly 32 bytes.
func (c *Client) PeerPublicKey(ctx context.Context, id, token string) ([]byte, error) {
	if !opaque(id) || !opaque(token) {
		return nil, fmt.Errorf("invalid session id or token")
	}
	var out struct {
		PublicKey string `json:"public_key"`
	}
	if err := c.request(ctx, http.MethodGet, "/sessions/"+id+"/peer", token, nil, http.StatusOK, &out); err != nil {
		return nil, err
	}
	if out.PublicKey == "" {
		return nil, ErrPeerPending
	}
	key, err := base64.StdEncoding.Strict().DecodeString(out.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("decode peer public key: %w", err)
	}
	if len(key) != 32 || base64.StdEncoding.EncodeToString(key) != out.PublicKey {
		return nil, fmt.Errorf("invalid peer public key encoding")
	}
	return key, nil
}
