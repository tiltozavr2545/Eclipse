package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestViewerProfilesImportOnlyTheInvitedHost(t *testing.T) {
	base := t.TempDir()
	settings := filepath.Join(base, moonlightSettingsPath())
	if err := os.MkdirAll(filepath.Dir(settings), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := `[General]
certificate=@ByteArray(client-cert)
key=@ByteArray(client-key)
mdns=true
detectnetblocking=true
width=1920

[hosts]
size=2
1\uuid=host-a
1\hostname=First
1\srvcert=@ByteArray(cert-a)
1\localaddress=192.168.1.3
2\uuid=host-b
2\hostname=Second
2\srvcert=@ByteArray(cert-b)
2\remoteaddress=203.0.113.7

[hostsbackup]
size=2
1\uuid=host-a
1\srvcert=@ByteArray(backup-cert-a)
2\uuid=host-b
2\hostname=Second
2\srvcert=@ByteArray(backup-cert-b)
2\remoteaddress=203.0.113.7
`
	if err := os.WriteFile(settings, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	a, paired, err := prepareViewerProfile(base, "host-a", 24060)
	if err != nil || !paired {
		t.Fatalf("first host profile: paired=%v, error=%v", paired, err)
	}
	b, paired, err := prepareViewerProfile(base, "host-b", 24060)
	if err != nil || !paired || a == b {
		t.Fatalf("second host profile: paired=%v, error=%v", paired, err)
	}
	data, err := os.ReadFile(filepath.Join(b, moonlightSettingsPath()))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"mdns=false", "detectnetblocking=false", "certificate=@ByteArray(client-cert)",
		"key=@ByteArray(client-key)", "width=1920", `1\uuid=host-b`, `1\srvcert=@ByteArray(backup-cert-b)`,
		`1\manualaddress=127.0.0.1`, `1\manualport=24060`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("missing expected profile field %q", field)
		}
	}
	for _, field := range []string{"host-a", "cert-a", "192.168.1.3", "203.0.113.7", "hostsbackup"} {
		if strings.Contains(string(data), field) {
			t.Errorf("unexpected profile field %q", field)
		}
	}
	_, paired, err = prepareViewerProfile(base, "new-host", 24060)
	if err != nil || paired {
		t.Fatalf("new host profile: paired=%v, error=%v", paired, err)
	}
	original, err := os.ReadFile(settings)
	if err != nil || string(original) != legacy {
		t.Fatal("shared profile was modified")
	}
}

func TestSunshineIdentityRequiresTheBridgeAddress(t *testing.T) {
	for _, external := range []string{"", "127.0.0.1", "192.0.2.1"} {
		t.Run(external, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/serverinfo" {
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				fmt.Fprintf(w, `<root status_code="200"><uniqueid>my-host</uniqueid><LocalIP>127.0.0.1</LocalIP><ExternalIP>%s</ExternalIP><HttpsPort>24055</HttpsPort><ExternalPort>24060</ExternalPort></root>`, external)
			}))
			defer server.Close()
			id, err := identifySunshine(t.Context(), strings.TrimPrefix(server.URL, "http://"))
			if external == "192.0.2.1" {
				if err == nil {
					t.Fatal("external stream address accepted")
				}
			} else if err != nil || id != "my-host" {
				t.Fatalf("identify Sunshine: %q, %v", id, err)
			}
		})
	}
}

func TestViewerOutcomeReadsRedirectAndSplitLogLines(t *testing.T) {
	var outcome viewerOutcome
	for _, part := range []string{"Redirecting log output to /sample/Moonlight-123.log\r\n",
		"00:00:01 - SDL Info (0): Received first ", "video packet after 200 ms\n",
		"00:00:10 - Qt Critical: Playback ended with an error\n"} {
		_, _ = outcome.Write([]byte(part))
	}
	if outcome.log != "Moonlight-123.log" || !outcome.video || !outcome.failed {
		t.Fatal("incomplete Moonlight outcome")
	}
}
