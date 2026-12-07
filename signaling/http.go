package signaling

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const maxBody = 2 << 10 // 2 KiB

type createReq struct {
	PublicKey     string `json:"public_key"`
	StreamAddress string `json:"stream_address"`
}

type redeemReq struct {
	InvitationCode string `json:"invitation_code"`
	PublicKey      string `json:"public_key"`
}

type createResp struct {
	SessionID      string `json:"session_id"`
	InvitationCode string `json:"invitation_code"`
	HostToken      string `json:"host_token"`
}

type redeemResp struct {
	SessionID     string `json:"session_id"`
	GuestToken    string `json:"guest_token"`
	StreamAddress string `json:"stream_address,omitempty"`
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dst)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))
		if errors.Is(err, io.EOF) {
			return true
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		writeError(w, http.StatusRequestEntityTooLarge)
	} else {
		writeError(w, http.StatusBadRequest)
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// NewHandler exposes the local signaling prototype API.
func NewHandler(store *Store) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /sessions", func(w http.ResponseWriter, r *http.Request) {
		var req createReq
		if !decodeBody(w, r, &req) {
			return
		}
		result, err := store.CreateWithAddress(req.PublicKey, req.StreamAddress)
		if err != nil {
			mapStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, createResp{
			SessionID:      result.SessionID,
			InvitationCode: result.InvitationCode,
			HostToken:      result.HostToken,
		})
	})

	mux.HandleFunc("POST /invitations/redeem", func(w http.ResponseWriter, r *http.Request) {
		var req redeemReq
		if !decodeBody(w, r, &req) {
			return
		}
		result, err := store.Redeem(req.InvitationCode, req.PublicKey)
		if err != nil {
			mapStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, redeemResp{
			SessionID:     result.SessionID,
			GuestToken:    result.GuestToken,
			StreamAddress: result.StreamAddress,
		})
	})

	mux.HandleFunc("GET /sessions/{id}/peer", func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized)
			return
		}
		publicKey, err := store.Peer(r.PathValue("id"), token)
		if err != nil {
			mapStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"public_key": publicKey})
	})

	mux.HandleFunc("DELETE /sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized)
			return
		}
		err := store.Close(r.PathValue("id"), token)
		if err != nil {
			mapStoreError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("PUT /sessions/{id}/candidates", func(w http.ResponseWriter, r *http.Request) {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized)
			return
		}
		var set CandidateSet
		if !decodeBody(w, r, &set) {
			return
		}
		if err := store.PublishCandidates(r.PathValue("id"), token, set); err != nil {
			mapStoreError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /sessions/{id}/candidates", func(w http.ResponseWriter, r *http.Request) {
		set, err := store.ReadCandidates(r.PathValue("id"), bearerToken(r))
		if err != nil {
			mapStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, set)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) string {
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
		return fields[1]
	}
	return ""
}

func writeError(w http.ResponseWriter, status int) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	http.Error(w, http.StatusText(status), status)
}

func mapStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidKey), errors.Is(err, ErrInvalidAddress), errors.Is(err, ErrInvalidCandidates):
		writeError(w, http.StatusBadRequest)
	case errors.Is(err, ErrUnauthorized):
		writeError(w, http.StatusUnauthorized)
	case errors.Is(err, ErrStaleGeneration):
		writeError(w, http.StatusConflict)
	case errors.Is(err, ErrInvitationUnavailable):
		writeError(w, http.StatusNotFound)
	default:
		writeError(w, http.StatusInternalServerError)
	}
}
