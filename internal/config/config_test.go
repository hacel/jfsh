package config

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func keyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func runBatch(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range batch {
			out = append(out, runBatch(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func newTestServer(t *testing.T, onAuth func(username, password string) (token, userID string, status int), onLogout func() int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/Users/AuthenticateByName":
			var body struct {
				Username string `json:"Username"`
				Pw       string `json:"Pw"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			token, userID, status := onAuth(body.Username, body.Pw)
			if status != http.StatusOK {
				w.WriteHeader(status)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"AccessToken": token,
				"User":        map[string]any{"Id": userID},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/Sessions/Logout":
			if onLogout != nil {
				w.WriteHeader(onLogout())
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestFirstLaunchConfigAndLogin(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	configPath := filepath.Join(dir, "jfsh.yaml")
	statePath := filepath.Join(dir, "state.yaml")

	server := newTestServer(t, func(username, password string) (string, string, int) {
		if username == "alice" && password == "secret" {
			return "alice-token", "alice-id", http.StatusOK
		}
		return "", "", http.StatusUnauthorized
	}, nil)

	session, m, err := Load("0.3.0", configPath, statePath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if session != nil {
		t.Fatalf("expected nil session on first launch")
	}
	if m.rows[m.cursor] != rowHost {
		t.Fatalf("cursor = %v, want rowHost", m.rows[m.cursor])
	}
	if !strings.Contains(m.View(), "Config") || !strings.Contains(m.View(), "Log in") {
		t.Fatalf("expected Config header and Log in row in View()")
	}
	if _, quitCmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); quitCmd == nil {
		t.Fatalf("expected Esc to quit when logged out")
	} else if _, ok := quitCmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg on Esc when logged out")
	}

	// Edit Device and Skip Segments before logging in.
	for m.rows[m.cursor] != rowDevice {
		m, _ = m.Update(keyRune('j'))
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.fields[0].input.SetValue("living-room")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.settings.Device != "living-room" {
		t.Fatalf("Device = %q, want living-room", m.settings.Device)
	}
	m, _ = m.Update(keyRune('j')) // Skip Segments
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.inSegments || !strings.Contains(m.View(), "Skip Segments") {
		t.Fatalf("expected Skip Segments sub-view")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace}) // toggle Intro
	if !slices.Equal(m.settings.SkipSegments, []string{"Intro"}) {
		t.Fatalf("SkipSegments = %v, want [Intro]", m.settings.SkipSegments)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc}) // return to Config (not quit)
	if m.inSegments || m.rows[m.cursor] != rowSkipSegments {
		t.Fatalf("expected Esc from Skip Segments to return to Config on rowSkipSegments, got inSegments=%v row=%v", m.inSegments, m.rows[m.cursor])
	}

	// Select Log in (opens Account form since host/username are unset).
	m, _ = m.Update(keyRune('G'))
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.formKind != formAccount || m.fieldFocus != 0 {
		t.Fatalf("formKind=%v focus=%d, want formAccount/0", m.formKind, m.fieldFocus)
	}
	m.fields[0].input.SetValue(server.URL + "/")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.fields[1].input.SetValue("alice")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.fields[2].input.SetValue("secret")
	var cmd tea.Cmd
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.busy {
		t.Fatalf("expected busy=true during login")
	}

	var result authResult
	for _, msg := range runBatch(cmd) {
		if ar, ok := msg.(authResult); ok {
			result = ar
		}
	}
	m, cmd = m.Update(result)
	if m.session == nil || m.session.Token != "alice-token" || m.session.UserID != "alice-id" {
		t.Fatalf("unexpected session after login: %+v (err=%v)", m.session, m.err)
	}
	if updated, ok := cmd().(SessionUpdatedMsg); !ok || !updated.Reload {
		t.Fatalf("expected SessionUpdatedMsg{Reload: true}, got %#v", updated)
	}

	var savedSettings settings
	if err := readYAML(configPath, &savedSettings); err != nil {
		t.Fatalf("readYAML settings: %v", err)
	}
	if savedSettings.Host != server.URL || savedSettings.Username != "alice" || savedSettings.Device != "living-room" || !slices.Equal(savedSettings.SkipSegments, []string{"Intro"}) {
		t.Fatalf("unexpected persisted settings: %+v", savedSettings)
	}
}

func TestReadOnlyAutoLoginSessionOverridesLogoutAndUnauthorized(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	targetConfig := filepath.Join(dir, "store-jfsh.yaml")
	configPath := filepath.Join(dir, "jfsh.yaml")
	statePath := filepath.Join(dir, "state.yaml")
	passwordPath := filepath.Join(dir, "password")
	if err := os.WriteFile(passwordPath, []byte("file-pass\n"), 0o600); err != nil {
		t.Fatalf("write password file: %v", err)
	}

	logoutCalled := false
	server := newTestServer(t, func(username, password string) (string, string, int) {
		if username == "bob" && password == "file-pass" {
			return "bob-token", "bob-id", http.StatusOK
		}
		return "", "", http.StatusUnauthorized
	}, func() int {
		logoutCalled = true
		return http.StatusInternalServerError
	})

	initialSettings := settings{
		Host:         server.URL,
		Username:     "bob",
		Device:       "desk",
		SkipSegments: []string{"Intro"},
		PasswordFile: passwordPath,
	}
	if err := writeSettings(targetConfig, initialSettings); err != nil {
		t.Fatalf("writeSettings: %v", err)
	}
	if err := os.Symlink(targetConfig, configPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	beforeBytes, err := os.ReadFile(targetConfig)
	if err != nil {
		t.Fatalf("read targetConfig: %v", err)
	}

	// Startup with password_file auto-authenticates asynchronously via Init().
	session, m, err := Load("0.3.0", configPath, statePath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if session != nil || !m.busy {
		t.Fatalf("expected nil session and busy=true for password_file auto-login, got session=%v busy=%v", session, m.busy)
	}
	var result authResult
	for _, msg := range runBatch(m.Init()) {
		if ar, ok := msg.(authResult); ok {
			result = ar
		}
	}
	var cmd tea.Cmd
	m, cmd = m.Update(result)
	if m.session == nil || m.session.Token != "bob-token" {
		t.Fatalf("expected authenticated session after auto-login, got %+v (err=%v)", m.session, m.err)
	}
	if updated, ok := cmd().(SessionUpdatedMsg); !ok || !updated.Reload {
		t.Fatalf("expected SessionUpdatedMsg{Reload: true}")
	}

	// Read-only Host/Username are skipped; cursor starts on Device and Esc closes when authenticated.
	m, _ = m.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	m.Open()
	if m.rows[m.cursor] != rowDevice {
		t.Fatalf("expected cursor to start on rowDevice for read-only config, got %v", m.rows[m.cursor])
	}
	m, _ = m.Update(keyRune('k'))
	if m.rows[m.cursor] != rowDevice {
		t.Fatalf("expected k to stay on rowDevice and skip read-only rows, got %v", m.rows[m.cursor])
	}
	if !strings.Contains(m.View(), "Read-only config") {
		t.Fatalf("expected unmodified read-only header notice in View()")
	}
	if h := lipgloss.Height(m.View()); h != 14 {
		t.Fatalf("tight Config View() height = %d, want 14", h)
	}
	if _, closeCmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); closeCmd == nil {
		t.Fatalf("expected Esc to close when logged in")
	} else if _, ok := closeCmd().(ClosedMsg); !ok {
		t.Fatalf("expected ClosedMsg on Esc when logged in")
	}

	// Modify Device and SkipSegments in-session; indicators persist across Open() and clear on revert.
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if h := lipgloss.Height(m.View()); h != 14 {
		t.Fatalf("Device form View() height = %d, want 14", h)
	}
	m.fields[0].input.SetValue("couch")
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if updated, ok := cmd().(SessionUpdatedMsg); !ok || updated.Reload {
		t.Fatalf("expected SessionUpdatedMsg{Reload: false} after Device update")
	}
	m, _ = m.Update(keyRune('j')) // Skip Segments
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // toggle Intro off
	if len(m.session.SkipSegments) != 0 {
		t.Fatalf("expected empty SkipSegments, got %v", m.session.SkipSegments)
	}
	if updated, ok := cmd().(SessionUpdatedMsg); !ok || updated.Reload {
		t.Fatalf("expected SessionUpdatedMsg{Reload: false}")
	}
	if !strings.Contains(m.View(), "Disabled (session)") || !strings.Contains(m.View(), "Read-only · modified for session") {
		t.Fatalf("expected session badges in Skip Segments sub-view, got:\n%s", m.View())
	}
	if h := lipgloss.Height(m.View()); h != 14 {
		t.Fatalf("Skip Segments View() height = %d, want 14", h)
	}

	// Reopening Config keeps the persistent modified indicators.
	m.Open()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	view := m.View()
	if h := lipgloss.Height(view); h != 24 {
		t.Fatalf("Config View() height = %d, want 24", h)
	}
	if !strings.Contains(view, "Read-only · modified for session") || !strings.Contains(view, "couch (session)") || !strings.Contains(view, "None (session)") {
		t.Fatalf("expected persistent session-modified indicators after Open(), got:\n%s", view)
	}

	// Reverting both values back to disk clears all modified indicators automatically.
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.fields[0].input.SetValue("desk")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = m.Update(keyRune('j')) // Skip Segments
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // toggle Intro back on
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	view = m.View()
	if strings.Contains(view, "(session)") || !strings.Contains(view, "Read-only config") {
		t.Fatalf("expected session badges to clear after reverting to disk values, got:\n%s", view)
	}

	// Confirmed Log out transitions to logged-out mode in the same model.
	m, _ = m.Update(keyRune('G'))
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.confirmLogout {
		t.Fatalf("expected confirmLogout=true")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.confirmLogout {
		t.Fatalf("Esc should cancel logout confirmation")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	var lres logoutResult
	for _, msg := range runBatch(cmd) {
		if lr, ok := msg.(logoutResult); ok {
			lres = lr
		}
	}
	m, cmd = m.Update(lres)
	if !logoutCalled || m.session != nil || m.rows[m.cursor] != rowLogin {
		t.Fatalf("unexpected state after logout: logoutCalled=%v session=%v cursor=%v", logoutCalled, m.session, m.rows[m.cursor])
	}
	if _, ok := cmd().(LoggedOutMsg); !ok {
		t.Fatalf("expected LoggedOutMsg after logout")
	}

	// SetUnauthorized clears state.yaml and positions cursor on Log in.
	m.session = &Session{Host: server.URL, Token: "stale", UserID: "bob-id"}
	m.state.Token = "stale"
	m.state.UserID = "bob-id"
	m.SetUnauthorized(errors.New("session expired"))
	if m.session != nil || m.rows[m.cursor] != rowLogin || m.err == nil {
		t.Fatalf("unexpected state after SetUnauthorized: session=%v cursor=%v err=%v", m.session, m.rows[m.cursor], m.err)
	}
	var savedState state
	if err := readYAML(statePath, &savedState); err != nil {
		t.Fatalf("readYAML state: %v", err)
	}
	if savedState.Token != "" || savedState.UserID != "" || savedState.DeviceID == "" {
		t.Fatalf("expected cleared token/userID with preserved deviceID: %+v", savedState)
	}

	afterBytes, err := os.ReadFile(targetConfig)
	if err != nil {
		t.Fatalf("re-read targetConfig: %v", err)
	}
	if string(afterBytes) != string(beforeBytes) {
		t.Fatalf("read-only config file was modified")
	}
}

func TestPasswordFileFailureAndInvalidHostFallback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	configPath := filepath.Join(dir, "jfsh.yaml")
	statePath := filepath.Join(dir, "state.yaml")

	server := newTestServer(t, func(username, password string) (string, string, int) {
		return "", "", http.StatusUnauthorized
	}, nil)

	if err := writeSettings(configPath, settings{
		Host:         server.URL,
		Username:     "carol",
		PasswordFile: filepath.Join(dir, "missing-password"),
	}); err != nil {
		t.Fatalf("writeSettings: %v", err)
	}

	_, m, err := Load("0.3.0", configPath, statePath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var result authResult
	for _, msg := range runBatch(m.Init()) {
		if ar, ok := msg.(authResult); ok {
			result = ar
		}
	}
	m, _ = m.Update(result)
	if m.err == nil || m.formKind != formNone {
		t.Fatalf("startup password_file failure should stay in browse mode with error, got form=%v err=%v", m.formKind, m.err)
	}

	// Manually selecting Log in on a failing password_file falls back to the password prompt.
	var cmd tea.Cmd
	m, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, msg := range runBatch(cmd) {
		if ar, ok := msg.(authResult); ok {
			result = ar
		}
	}
	m, _ = m.Update(result)
	if m.formKind != formPassword || m.err == nil {
		t.Fatalf("manual password_file failure should open formPassword with error, got form=%v err=%v", m.formKind, m.err)
	}

	// Invalid host in config routes Log in to Account form focused on Host.
	if err := writeSettings(configPath, settings{Host: "invalid-host", Username: "carol"}); err != nil {
		t.Fatalf("writeSettings invalid host: %v", err)
	}
	_, m, err = Load("0.3.0", configPath, statePath)
	if err != nil {
		t.Fatalf("Load invalid host: %v", err)
	}
	if m.err == nil {
		t.Fatalf("expected initialErr for invalid host")
	}
	m, _ = m.Update(keyRune('G'))
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.formKind != formAccount || m.fieldFocus != 0 {
		t.Fatalf("expected formAccount focused on Host, got form=%v focus=%d", m.formKind, m.fieldFocus)
	}
}
