package sunshine

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestSunshineDigest(t *testing.T) {
	login := generatedLogin{Password: "abc", Salt: "xyz"}
	want := "6D97EE6EC6CB080FA0D24562A3D5A09CC59798E0493C6F1A46872C325E7912F3"
	if login.credentials().Password != want {
		t.Fatal("password digest does not match Sunshine's reversed uppercase SHA-256")
	}
}

func TestPrepareAndRevealLogin(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "sunshine.conf")
	state := filepath.Join(dir, "custom.json")
	if err := os.WriteFile(config, []byte("file_state = custom.json\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte(`{"root":{"uniqueid":"existing-id"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var launches sync.WaitGroup
	for range 4 {
		launches.Go(func() {
			if err := Prepare(dir, config); err != nil {
				t.Error(err)
			}
		})
	}
	launches.Wait()
	login, err := ReadLogin(dir, config)
	if err != nil || login == nil || login.Username != username || len(login.Password) != 32 {
		t.Fatal("generated login unavailable", err)
	}
	document, _, err := readCredentials(state)
	if err != nil || string(document["root"]) != `{"uniqueid":"existing-id"}` {
		t.Fatal("pairing state was not preserved", err)
	}
	changed := `{"username":"custom","password":"changed","salt":"custom-salt","root":{"uniqueid":"existing-id"}}`
	if err := os.WriteFile(state, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Prepare(dir, config); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(state)
	if err != nil || string(data) != changed {
		t.Fatal("existing Sunshine login was overwritten", err)
	}
	if login, err := ReadLogin(dir, config); err != nil || login != nil {
		t.Fatal("reveal returned a stale login", err)
	}
}
