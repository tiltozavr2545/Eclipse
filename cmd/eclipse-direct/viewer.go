package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/tiltozavr2545/Eclipse/internal/tunnel"
)

const viewerLoopback = "127.0.0.1"

var (
	gameStreamID = regexp.MustCompile(`^[a-zA-Z0-9-]{1,64}$`)
	moonlightLog = regexp.MustCompile(`^Moonlight-[0-9]+\.log$`)
)

// identifySunshine reads the persistent host ID over the established tunnel.
// The bundled host supplies only loopback addresses to the local viewer.
func identifySunshine(ctx context.Context, address string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		Timeout:       time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/serverinfo", nil)
	if err != nil {
		return "", err
	}
	for {
		reply, err := client.Do(request)
		if err == nil {
			defer reply.Body.Close()
			var info struct {
				Status       string `xml:"status_code,attr"`
				ID           string `xml:"uniqueid"`
				Local        string `xml:"LocalIP"`
				External     string `xml:"ExternalIP"`
				HTTPSPort    int    `xml:"HttpsPort"`
				ExternalPort int    `xml:"ExternalPort"`
			}
			if reply.StatusCode != http.StatusOK ||
				xml.NewDecoder(io.LimitReader(reply.Body, 64<<10)).Decode(&info) != nil ||
				info.Status != "200" || !gameStreamID.MatchString(info.ID) {
				return "", errors.New("invalid Sunshine server information")
			}
			if (info.Local != "" && info.Local != viewerLoopback) ||
				(info.External != "" && info.External != viewerLoopback) ||
				info.HTTPSPort != tunnel.BundledStreamPort-5 ||
				info.ExternalPort != tunnel.BundledStreamPort {
				return "", errors.New("Sunshine advertised a stream address outside the bridge")
			}
			return info.ID, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Moonlight 6.2 portable mode uses an INI file in its working directory. Give
// each Sunshine ID its own profile, importing only its pairing from the old
// shared profile. Keep the Qt-escaped client identity and preferences verbatim.
func prepareViewerProfile(base, hostID string, port int) (string, bool, error) {
	profile := filepath.Join(base, "Eclipse Direct", fmt.Sprintf("%x", sha256.Sum256([]byte(hostID))))
	settings := filepath.Join(profile, moonlightSettingsPath())
	source, err := os.ReadFile(settings)
	if errors.Is(err, os.ErrNotExist) {
		source, err = os.ReadFile(filepath.Join(base, moonlightSettingsPath()))
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(settings), 0700); err != nil {
		return "", false, err
	}
	if err := os.WriteFile(filepath.Join(profile, "portable.dat"), nil, 0600); err != nil {
		return "", false, err
	}
	paired, err := writeViewerSettings(settings, source, hostID, port)
	return profile, paired, err
}

func moonlightSettingsPath() string {
	organization := "Moonlight Game Streaming Project"
	if runtime.GOOS == "darwin" {
		// QSettings uses organizationDomain on Darwin, including in INI mode.
		organization = "moonlight-stream.com"
	}
	return filepath.Join(organization, "Moonlight.ini")
}

func writeViewerSettings(path string, source []byte, hostID string, port int) (bool, error) {
	sections := make(map[string][]string)
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(source), "\r\n", "\n"), "\n") {
		if name, ok := strings.CutPrefix(line, "["); ok && strings.HasSuffix(name, "]") {
			section = strings.TrimSuffix(name, "]")
		} else if line != "" {
			sections[section] = append(sections[section], line)
		}
	}
	var result strings.Builder
	result.WriteString("[General]\nmdns=false\ndetectnetblocking=false\n")
	for _, line := range sections["General"] {
		key, _, ok := strings.Cut(line, "=")
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "mdns", "detectnetblocking":
			continue
		}
		if ok {
			result.WriteString(line + "\n")
		}
	}

	hosts := sections["hosts"]
	for _, line := range sections["hostsbackup"] {
		if size, ok := strings.CutPrefix(line, "size="); ok {
			if count, _ := strconv.Atoi(size); count > 0 {
				hosts = sections["hostsbackup"]
			}
			break
		}
	}
	paired := writeViewerHost(&result, hosts, hostID, port)
	file, err := os.CreateTemp(filepath.Dir(path), ".moonlight-settings-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(result.String())
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return false, err
	}
	return paired, os.Rename(file.Name(), path)
}

func writeViewerHost(result *strings.Builder, hosts []string, hostID string, port int) bool {
	values := make(map[string]string, len(hosts))
	var prefix string
	for _, line := range hosts {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		values[key] = value
		if index, field, ok := strings.Cut(key, `\`); ok && field == "uuid" && value == hostID {
			prefix = index + `\`
		}
	}
	cert := values[prefix+"srvcert"]
	if prefix == "" || cert == "" || cert == "@ByteArray()" {
		return false
	}
	fmt.Fprintf(result, "\n[hosts]\nsize=1\n1\\uuid=%s\n1\\manualaddress=%s\n1\\manualport=%d\n",
		hostID, viewerLoopback, port)
	fmt.Fprintf(result, "1\\hostname=%s\n1\\srvcert=%s\n", values[prefix+"hostname"], cert)
	return true
}

func (v viewerProcess) verifyPair(ctx context.Context) error {
	probe, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	command, err := component(probe, v.path, v.dir, []string{"list", v.address})
	if err != nil {
		return err
	}
	command.Stdout, command.Stderr = io.Discard, io.Discard
	return command.Run()
}

type viewerProcess struct {
	path, dir, address string
}

// Qt exits with status zero after dismissing its error dialogs. Check that the
// stream received video and capture Moonlight's explicit playback errors.
func (v viewerProcess) stream(ctx context.Context, args []string) error {
	command, err := component(ctx, v.path, v.dir, args)
	if err != nil {
		return componentFailure("Moonlight", "стрим", err)
	}
	var outcome viewerOutcome
	command.Stdout, command.Stderr = io.Discard, &outcome
	err = command.Run()
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return componentFailure("Moonlight", "стрим", err)
	}
	if name := outcome.log; name != "" {
		if file, err := os.Open(filepath.Join(v.dir, name)); err == nil {
			_, _ = io.Copy(&outcome, file)
			_ = file.Close()
		}
	}
	if !outcome.video || outcome.failed {
		return sessionFailure("Moonlight не смог воспроизвести стрим. Проверь сообщение в окне Moonlight и настройки Sunshine.",
			errors.New("Moonlight exited without a successful stream"))
	}
	return nil
}

type viewerOutcome struct {
	line          []byte
	log           string
	video, failed bool
	discardLine   bool
}

func (o *viewerOutcome) Write(data []byte) (int, error) {
	for _, b := range data {
		if b != '\n' {
			if len(o.line) < 4096 && !o.discardLine {
				o.line = append(o.line, b)
			} else {
				o.discardLine = true
			}
			continue
		}
		if !o.discardLine {
			line := string(bytes.TrimSpace(o.line))
			if path, ok := strings.CutPrefix(line, "Redirecting log output to "); ok {
				if base := filepath.Base(path); moonlightLog.MatchString(base) {
					o.log = base
				}
			}
			if _, message, ok := strings.Cut(line, " - "); ok {
				o.video = o.video || strings.HasPrefix(message, "SDL Info (0): Received first video packet after ")
				o.failed = o.failed || strings.HasPrefix(message, "Qt Critical: ")
			}
		}
		o.line = o.line[:0]
		o.discardLine = false
	}
	return len(data), nil
}
