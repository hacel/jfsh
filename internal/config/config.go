// Package config loads application settings, manages authentication state, and provides the Config TUI.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/hacel/jfsh/internal/jellyfin"
	"gopkg.in/yaml.v3"
)

type settings struct {
	Host         string   `yaml:"host,omitempty"`
	Username     string   `yaml:"username,omitempty"`
	Device       string   `yaml:"device,omitempty"`
	SkipSegments []string `yaml:"skip_segments,omitempty"`
	PasswordFile string   `yaml:"password_file,omitempty"`
}

type state struct {
	DeviceID string `yaml:"device_id"`
	Token    string `yaml:"token,omitempty"`
	UserID   string `yaml:"user_id,omitempty"`
}

// Session contains the authenticated Jellyfin client and active runtime settings.
type Session struct {
	Client       *jellyfin.Client
	Host         string
	UserID       string
	Token        string
	SkipSegments []string
}

func readYAML(path string, value any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(data, value); err != nil {
		return fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return nil
}

func marshalYAML(value any) ([]byte, error) {
	data, err := yaml.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("failed to encode YAML: %w", err)
	}
	return data, nil
}

func isReadOnly(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && (info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o200 == 0)
}

func resolveDevice(configured string) string {
	if configured != "" {
		return configured
	}
	hostname, _ := os.Hostname()
	return hostname
}

func writeSettings(path string, value settings) error {
	if isReadOnly(path) {
		return fmt.Errorf("%s is read-only; update its declarative configuration instead", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}
	data, err := marshalYAML(value)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("failed to write settings: %w", err)
	}
	return nil
}

func writeState(path string, value state) error {
	if _, err := os.Stat(filepath.Dir(path)); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("failed to create state directory: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("failed to inspect state directory: %w", err)
	}
	data, err := marshalYAML(value)
	if err != nil {
		return err
	}

	// Write and rename in the same directory so interrupted writes cannot corrupt state.
	file, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return fmt.Errorf("failed to create temporary state file: %w", err)
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return fmt.Errorf("failed to secure temporary state file: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return fmt.Errorf("failed to write state: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close state: %w", err)
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return fmt.Errorf("failed to replace state: %w", err)
	}
	return nil
}

func buildSession(currentSettings settings, currentState state, clientVersion string) (*Session, error) {
	client, err := jellyfin.NewClient(
		currentSettings.Host,
		resolveDevice(currentSettings.Device),
		currentState.DeviceID,
		clientVersion,
		currentState.Token,
	)
	if err != nil {
		return nil, err
	}
	return &Session{
		Client:       client,
		Host:         currentSettings.Host,
		UserID:       currentState.UserID,
		Token:        currentState.Token,
		SkipSegments: slices.Clone(currentSettings.SkipSegments),
	}, nil
}

func authenticateAndPersist(currentSettings settings, currentState state, readOnly bool, clientVersion, configPath, statePath, host, username, password string) (*Session, settings, state, error) {
	host, err := jellyfin.NormalizeHost(host)
	if err != nil {
		return nil, currentSettings, currentState, err
	}
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, currentSettings, currentState, errors.New("username cannot be empty")
	}
	settingsChanged := host != currentSettings.Host || username != currentSettings.Username
	if settingsChanged && readOnly {
		return nil, currentSettings, currentState, fmt.Errorf("%s is read-only; update its declarative configuration instead", configPath)
	}

	token, userID, err := jellyfin.Authenticate(host, username, password, resolveDevice(currentSettings.Device), currentState.DeviceID, clientVersion)
	if err != nil {
		return nil, currentSettings, currentState, err
	}

	nextSettings := currentSettings
	nextSettings.Host = host
	nextSettings.Username = username
	nextState := currentState
	nextState.Token = token
	nextState.UserID = userID

	session, err := buildSession(nextSettings, nextState, clientVersion)
	if err != nil {
		return nil, currentSettings, currentState, err
	}
	if settingsChanged {
		if err := writeSettings(configPath, nextSettings); err != nil {
			return nil, currentSettings, currentState, err
		}
	}
	if err := writeState(statePath, nextState); err != nil {
		return nil, currentSettings, currentState, err
	}
	return session, nextSettings, nextState, nil
}

func clearAuthState(currentState state, statePath string, client *jellyfin.Client, callServer bool) (state, error) {
	if callServer && client != nil {
		if err := client.Logout(); err != nil {
			slog.Warn("failed to end Jellyfin session", "err", err)
		}
	}
	nextState := currentState
	nextState.Token = ""
	nextState.UserID = ""
	if err := writeState(statePath, nextState); err != nil {
		return currentState, err
	}
	return nextState, nil
}

// Load reads settings and state from disk and returns an authenticated Session (when a saved
// token is available) together with the unified Config TUI model.
func Load(clientVersion, configPath, statePath string) (*Session, Model, error) {
	var currentSettings settings
	if err := readYAML(configPath, &currentSettings); err != nil {
		return nil, Model{}, err
	}
	var currentState state
	if err := readYAML(statePath, &currentState); err != nil {
		return nil, Model{}, err
	}

	if currentState.DeviceID == "" {
		currentState.DeviceID = uuid.NewString()
		if err := writeState(statePath, currentState); err != nil {
			return nil, Model{}, err
		}
	}

	var initialErr error
	if currentSettings.Host != "" {
		normalized, err := jellyfin.NormalizeHost(currentSettings.Host)
		if err != nil {
			initialErr = err
		} else {
			currentSettings.Host = normalized
		}
	}

	var session *Session
	if initialErr == nil && currentSettings.Host != "" && currentSettings.Username != "" && currentState.Token != "" && currentState.UserID != "" {
		var err error
		session, err = buildSession(currentSettings, currentState, clientVersion)
		if err != nil {
			initialErr = err
			slog.Error("failed to initialize session", "err", err)
		}
	}

	return session, newModel(session, currentSettings, currentState, isReadOnly(configPath), clientVersion, configPath, statePath, initialErr), nil
}
