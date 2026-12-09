package inviteclient

import "testing"

func TestInviteLineRoundTrip(t *testing.T) {
	code := "YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY38_9"[:43]
	for _, origin := range []string{
		"http://192.168.10.24:8080", "https://signal.example.test", "http://127.0.0.1:8080",
	} {
		line := InviteLine(origin, code)
		gotOrigin, gotCode, err := ParseInviteLine(line)
		if err != nil {
			t.Fatalf("ParseInviteLine(%q): %v", line, err)
		}
		if gotOrigin != origin || gotCode != code {
			t.Fatalf("round trip mismatch: %q/%q want %q/%q", gotOrigin, gotCode, origin, code)
		}
	}
}

func TestParseInviteLineAcceptsTrims(t *testing.T) {
	code := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for _, line := range []string{
		"  http://192.168.10.24:8080 " + code + "  \r\n",
		"http://192.168.10.24:8080 " + code,
	} {
		origin, got, err := ParseInviteLine(line)
		if err != nil {
			t.Fatalf("ParseInviteLine(%q): %v", line, err)
		}
		if origin != "http://192.168.10.24:8080" || got != code {
			t.Fatalf("unexpected split for %q: %q/%q", line, origin, got)
		}
	}
}

func TestParseInviteLineRejects(t *testing.T) {
	code := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	for _, line := range []string{
		"",
		" ",
		"   ",
		code,                        // code only, no origin
		"http://192.168.10.24:8080", // origin only, no code
		"http://192.168.10.24:8080 " + code + " extra",
		"http://192.168.10.24:8080\t" + code, // tab instead of ASCII space
		"http://192.168.10.24:8080  " + code,
		"http://192.168.10.24:8080 not-a-base64url-code",
		"http://192.168.10.24:8080 " + code + "!", // wrong length
	} {
		if _, _, err := ParseInviteLine(line); err == nil {
			t.Errorf("bad line accepted: %q", line)
		}
	}
}
