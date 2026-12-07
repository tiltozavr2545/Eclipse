package signaling

import (
	"errors"
	"net/netip"
	"slices"
)

const maxEndpointCandidates = 8

var (
	ErrInvalidCandidates = errors.New("signaling: invalid endpoint candidates")
	ErrStaleGeneration   = errors.New("signaling: stale generation")
)

// CandidateSet carries an ordered, generation-stamped list of endpoint candidates.
// A nil or zero-length Endpoints slice represents a cleared candidate set.
type CandidateSet struct {
	Generation uint64           `json:"generation"`
	Endpoints  []netip.AddrPort `json:"endpoints"`
}

// PublishCandidates validates, generation-checks, and stores the caller's candidate set.
// The host publishes its own candidates; the guest publishes its own.
// Each participant may only publish their own set.
func (s *Store) PublishCandidates(id, token string, cs CandidateSet) error {
	if cs.Generation == 0 || len(cs.Endpoints) > maxEndpointCandidates {
		return ErrInvalidCandidates
	}
	for _, endpoint := range cs.Endpoints {
		addr := endpoint.Addr().Unmap()
		if !endpoint.IsValid() || endpoint.Port() == 0 || endpoint.Addr().Zone() != "" ||
			addr.IsUnspecified() || addr.IsMulticast() {
			return ErrInvalidCandidates
		}
	}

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

	current := &record.guestCandidates
	if isHost {
		current = &record.hostCandidates
	}
	if cs.Generation <= current.Generation {
		return ErrStaleGeneration
	}
	*current = cloneCandidates(cs)

	return nil
}

// ReadCandidates returns the *other* participant's candidate set.
// The host sees the guest's set; the guest sees the host's set.
// Zero-value CandidateSet (Generation == 0) means the peer has not yet published.
func (s *Store) ReadCandidates(id, token string) (CandidateSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	record := s.active(id)
	if record == nil {
		return CandidateSet{}, ErrUnauthorized
	}

	isHost, isGuest := record.authenticate(token)
	if isHost {
		return cloneCandidates(record.guestCandidates), nil
	}
	if isGuest {
		return cloneCandidates(record.hostCandidates), nil
	}
	return CandidateSet{}, ErrUnauthorized
}

func cloneCandidates(set CandidateSet) CandidateSet {
	set.Endpoints = slices.Clone(set.Endpoints)
	return set
}
