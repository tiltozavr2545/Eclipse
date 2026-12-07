package signaling

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPInvitationFlow(t *testing.T) {
	store, err := NewStore(time.Minute, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(store)
	send := func(method, path, token, body string, status int, result any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s: got status %d and cache policy %q; want %d and no-store", method, path, rec.Code, rec.Header().Get("Cache-Control"), status)
		}
		if result != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	var host struct {
		ID     string `json:"session_id"`
		Invite string `json:"invitation_code"`
		Token  string `json:"host_token"`
	}
	key := publicKey(1)
	hostBody := `{"public_key":"` + key + `"}`
	send(http.MethodPost, "/sessions", "", hostBody+`{}`, 400, nil)
	send(http.MethodPost, "/sessions", "", `{"public_key":"`+strings.Repeat("x", 2048)+`"}`, 413, nil)
	send(http.MethodPost, "/sessions", "", hostBody, 201, &host)
	if host.ID == "" || host.Invite == "" || host.Token == "" {
		t.Fatal("incomplete host credentials")
	}
	var guest struct {
		ID    string `json:"session_id"`
		Token string `json:"guest_token"`
	}
	send(http.MethodPost, "/invitations/redeem", "", `{"invitation_code":"`+host.Invite+`","public_key":"`+publicKey(2)+`"}`, 200, &guest)
	if guest.ID != host.ID || guest.Token == "" {
		t.Fatal("incomplete guest credentials")
	}
	path := "/sessions/" + host.ID
	send(http.MethodGet, path+"/peer", "", "", 401, nil)
	var peer struct {
		Key string `json:"public_key"`
	}
	send(http.MethodGet, path+"/peer", guest.Token, "", 200, &peer)
	if peer.Key != key {
		t.Fatal("guest received the wrong peer key")
	}
	candidates := path + "/candidates"
	body := `{"generation":1,"endpoints":["192.0.2.10:51820"]}`
	send(http.MethodPut, candidates, host.Token, body, 204, nil)
	send(http.MethodPut, candidates, host.Token, body, 409, nil)
	send(http.MethodPut, candidates, guest.Token, `{"generation":1,"endpoints":["0.0.0.0:51820"]}`, 400, nil)
	send(http.MethodGet, candidates, "", "", 401, nil)
	var endpoints struct {
		Generation uint64
		Endpoints  []string
	}
	send(http.MethodGet, candidates, guest.Token, "", 200, &endpoints)
	if endpoints.Generation != 1 || len(endpoints.Endpoints) != 1 || endpoints.Endpoints[0] != "192.0.2.10:51820" {
		t.Fatalf("guest received the wrong candidates: %+v", endpoints)
	}
	send(http.MethodDelete, path, host.Token, "", 204, nil)
	send(http.MethodGet, path+"/peer", guest.Token, "", 401, nil)
}
