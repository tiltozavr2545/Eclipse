package signaling

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/netip"
	"sync"
	"time"
)

var (
	ErrInvalidAddress        = errors.New("signaling: invalid stream address")
	ErrInvalidKey            = errors.New("signaling: invalid public key")
	ErrInvitationUnavailable = errors.New("signaling: invitation unavailable")
	ErrUnauthorized          = errors.New("signaling: unauthorized session")
)

type digest = [sha256.Size]byte

type session struct {
	inviteHash      digest
	hostHash        digest
	guestHash       digest
	hostKey         string
	hostAddress     string
	guestKey        string
	expiresAt       time.Time
	hostCandidates  CandidateSet
	guestCandidates CandidateSet
}

// Store manages invitations and peer keys within one process.
type Store struct {
	mu       sync.Mutex
	sessions map[string]*session
	invites  map[digest]string
	ttl      time.Duration
	now      func() time.Time
}

// NewStore uses a fixed lifetime from session creation through closure or expiry.
func NewStore(ttl time.Duration, now func() time.Time) (*Store, error) {
	if ttl <= 0 {
		return nil, errors.New("signaling: session lifetime must be positive")
	}
	if now == nil {
		now = time.Now
	}
	return &Store{
		sessions: make(map[string]*session),
		invites:  make(map[digest]string),
		ttl:      ttl,
		now:      now,
	}, nil
}

// CreateResult contains the shareable invitation and the host's separate credential.
type CreateResult struct {
	SessionID      string
	InvitationCode string
	HostToken      string
}

// RedeemResult contains the guest's session identifier and credential.
type RedeemResult struct {
	SessionID     string
	GuestToken    string
	StreamAddress string
}

// Create registers a host and issues a single-use invitation.
func (s *Store) Create(hostKey string) (CreateResult, error) {
	return s.CreateWithAddress(hostKey, "")
}

// CreateWithAddress optionally advertises a reachable IPv4 stream address.
func (s *Store) CreateWithAddress(hostKey, address string) (CreateResult, error) {
	if address != "" {
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLoopback()) {
			return CreateResult{}, ErrInvalidAddress
		}
	}
	if !validPublicKey(hostKey) {
		return CreateResult{}, ErrInvalidKey
	}
	var entropy [96]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return CreateResult{}, err
	}
	result := CreateResult{
		SessionID:      base64.RawURLEncoding.EncodeToString(entropy[:32]),
		InvitationCode: base64.RawURLEncoding.EncodeToString(entropy[32:64]),
		HostToken:      base64.RawURLEncoding.EncodeToString(entropy[64:]),
	}
	inviteHash := sha256.Sum256([]byte(result.InvitationCode))

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, record := range s.sessions {
		if !now.Before(record.expiresAt) {
			s.remove(id, record)
		}
	}
	if s.sessions[result.SessionID] != nil || s.invites[inviteHash] != "" {
		return CreateResult{}, errors.New("signaling: credential collision")
	}
	s.sessions[result.SessionID] = &session{
		inviteHash:  inviteHash,
		hostHash:    sha256.Sum256([]byte(result.HostToken)),
		hostKey:     hostKey,
		hostAddress: address,
		expiresAt:   now.Add(s.ttl),
	}
	s.invites[inviteHash] = result.SessionID
	return result, nil
}

// Redeem claims an invitation for one guest.
func (s *Store) Redeem(invite, guestKey string) (RedeemResult, error) {
	if !validPublicKey(guestKey) {
		return RedeemResult{}, ErrInvalidKey
	}
	inviteHash := sha256.Sum256([]byte(invite))

	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.invites[inviteHash]
	record := s.active(id)
	if record == nil {
		return RedeemResult{}, ErrInvitationUnavailable
	}
	if guestKey == record.hostKey {
		return RedeemResult{}, ErrInvalidKey
	}
	var entropy [32]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return RedeemResult{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(entropy[:])
	record.guestHash = sha256.Sum256([]byte(token))
	record.guestKey = guestKey
	delete(s.invites, inviteHash)
	return RedeemResult{SessionID: id, GuestToken: token, StreamAddress: record.hostAddress}, nil
}

// Peer returns the other participant's key. The host sees an empty key until redemption.
func (s *Store) Peer(id, token string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.active(id)
	if record == nil {
		return "", ErrUnauthorized
	}
	isHost, isGuest := record.authenticate(token)
	if isHost {
		return record.guestKey, nil
	}
	if isGuest {
		return record.hostKey, nil
	}
	return "", ErrUnauthorized
}

// Close invalidates the session and its invitation for both participants.
func (s *Store) Close(id, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.active(id)
	if record == nil {
		return ErrUnauthorized
	}
	isHost, isGuest := record.authenticate(token)
	if !isHost && !isGuest {
		return ErrUnauthorized
	}
	s.remove(id, record)
	return nil
}

func (s *Store) active(id string) *session {
	record := s.sessions[id]
	if record != nil && !s.now().Before(record.expiresAt) {
		s.remove(id, record)
		return nil
	}
	return record
}

func (s *Store) remove(id string, record *session) {
	if record.guestKey == "" {
		delete(s.invites, record.inviteHash)
	}
	delete(s.sessions, id)
}

func (record *session) authenticate(token string) (isHost, isGuest bool) {
	hash := sha256.Sum256([]byte(token))
	isHost = subtle.ConstantTimeCompare(hash[:], record.hostHash[:]) == 1
	isGuest = subtle.ConstantTimeCompare(hash[:], record.guestHash[:]) == 1 && record.guestKey != ""
	return isHost, isGuest
}

func validPublicKey(key string) bool {
	if len(key) != base64.StdEncoding.EncodedLen(32) {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(key)
	return err == nil && len(decoded) == 32 && [32]byte(decoded) != [32]byte{} &&
		base64.StdEncoding.EncodeToString(decoded) == key
}
