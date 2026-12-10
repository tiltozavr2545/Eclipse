package sunshine

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const username = "Eclipse"

// ShutdownGrace gives Sunshine's own 10-second shutdown handler time to finish.
const ShutdownGrace = 12 * time.Second

type Login struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Salt     string `json:"salt"`
}

type generatedLogin struct {
	Password string `json:"password"`
	Salt     string `json:"salt"`
}

// Sunshine 2026.914 uses the uppercase SHA-256 digest in reverse byte order.
func (login generatedLogin) credentials() credentials {
	digest := sha256.Sum256([]byte(login.Password + login.Salt))
	slices.Reverse(digest[:])
	return credentials{username, fmt.Sprintf("%X", digest), login.Salt}
}

func secretPath(dataDir string) string {
	return filepath.Join(dataDir, "eclipse-web-login.json")
}

func credentialsPath(dataDir, configPath string) (string, error) {
	file, err := os.Open(configPath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	settings := make(map[string]string, 2)
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		key, value, _ := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if key == "credentials_file" || key == "file_state" {
			if _, seen := settings[key]; !seen {
				settings[key] = strings.TrimSpace(value)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}

	path := settings["credentials_file"]
	if path == "" {
		path = settings["file_state"]
	}
	if path == "" {
		path = "sunshine_state.json"
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dataDir, path)
	}
	return path, nil
}

func readCredentials(path string) (map[string]json.RawMessage, credentials, error) {
	document := make(map[string]json.RawMessage)
	var login credentials
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return document, login, nil
	}
	if err != nil {
		return nil, login, err
	}
	if err := json.Unmarshal(data, &document); err != nil || document == nil {
		return nil, login, errors.New("invalid Sunshine credentials document")
	}
	if err := json.Unmarshal(data, &login); err != nil {
		return nil, login, errors.New("invalid Sunshine credentials fields")
	}
	return document, login, nil
}

func readGenerated(path string) (generatedLogin, error) {
	var login generatedLogin
	data, err := os.ReadFile(path)
	if err != nil {
		return login, err
	}
	if err := json.Unmarshal(data, &login); err != nil || login.Password == "" || login.Salt == "" {
		return login, errors.New("invalid Eclipse web login")
	}
	return login, nil
}

// Prepare preserves the credentials and pairing data of an existing Sunshine host.
func Prepare(dataDir, configPath string) error {
	path, err := credentialsPath(dataDir, configPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dataDir, ".eclipse-web-login.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := lockLogin(lock); err != nil {
		return err
	}

	document, current, err := readCredentials(path)
	if err != nil || (current.Username != "" && current.Password != "" && current.Salt != "") {
		return err
	}

	login, err := loadOrCreateGenerated(secretPath(dataDir))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	hash := login.credentials()
	document["username"], _ = json.Marshal(hash.Username)
	document["password"], _ = json.Marshal(hash.Password)
	document["salt"], _ = json.Marshal(hash.Salt)
	return writeJSON(path, document)
}

// ReadLogin returns the generated password only while it is still accepted by Sunshine.
func ReadLogin(dataDir, configPath string) (*Login, error) {
	path, err := credentialsPath(dataDir, configPath)
	if err != nil {
		return nil, err
	}
	generated, err := readGenerated(secretPath(dataDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, current, err := readCredentials(path)
	if err != nil || current != generated.credentials() {
		return nil, err
	}
	return &Login{username, generated.Password}, nil
}

func loadOrCreateGenerated(path string) (generatedLogin, error) {
	login, err := readGenerated(path)
	if !errors.Is(err, os.ErrNotExist) {
		return login, err
	}
	var random [36]byte
	if _, err := rand.Read(random[:]); err != nil {
		return login, err
	}
	login = generatedLogin{
		Password: base64.RawURLEncoding.EncodeToString(random[:24]),
		Salt:     base64.RawURLEncoding.EncodeToString(random[24:]),
	}
	if err := writeJSON(path, login); err != nil {
		return generatedLogin{}, err
	}
	return login, nil
}

func writeJSON(path string, value any) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".eclipse-login-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(value)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
