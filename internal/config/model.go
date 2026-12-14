package config

import (
	"log/slog"
	"slices"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var skipSegmentTypes = []string{
	"Intro",
	"Outro",
	"Recap",
	"Preview",
	"Commercial",
	"Unknown",
}

// ClosedMsg signals the parent model to return from the Config view to browsing.
type ClosedMsg struct{}

// SessionUpdatedMsg delivers a newly created or updated Session to the parent model.
type SessionUpdatedMsg struct {
	Session *Session
	Reload  bool
}

// LoggedOutMsg signals the parent model that the user logged out and no active session remains.
type LoggedOutMsg struct{}

type authResult struct {
	session          *Session
	settings         settings
	state            state
	err              error
	fromPasswordFile bool
	startup          bool
}

type logoutResult struct {
	state state
	err   error
}

type rowKind int

const (
	rowHost rowKind = iota
	rowUsername
	rowDevice
	rowSkipSegments
	rowLogin
	rowReauth
	rowLogout
)

type formKind int

const (
	formNone formKind = iota
	formDevice
	formAccount
	formPassword
)

type formField struct {
	label string
	input textinput.Model
}

type keyMap struct {
	Up        key.Binding
	Down      key.Binding
	Top       key.Binding
	Bottom    key.Binding
	Select    key.Binding
	Toggle    key.Binding
	Back      key.Binding
	Close     key.Binding
	NextField key.Binding
	Submit    key.Binding
	Cancel    key.Binding
	ShowHelp  key.Binding
	CloseHelp key.Binding
	Quit      key.Binding
	ForceQuit key.Binding
}

func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Back, k.Select, k.Toggle, k.NextField, k.Submit, k.Cancel, k.ShowHelp, k.Quit}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.Top, k.Bottom},
		{k.Select, k.Toggle, k.Back, k.Close, k.Quit, k.CloseHelp},
	}
}

// Model is the unified Bubble Tea model for both initial login and in-app configuration.
type Model struct {
	session       *Session
	settings      settings
	diskSettings  settings
	state         state
	readOnly      bool
	hostname      string
	clientVersion string
	configPath    string
	statePath     string

	width   int
	height  int
	keyMap  keyMap
	help    help.Model
	spinner spinner.Model

	rows          []rowKind
	cursor        int
	inSegments    bool
	segmentCursor int
	confirmLogout bool
	busy          bool
	autoLogin     bool
	status        string
	err           error

	formKind   formKind
	fields     []formField
	fieldFocus int
}

func newField(label, value, placeholder string, echoPassword bool) formField {
	input := textinput.New()
	input.Prompt = ""
	input.Width = 40
	input.PlaceholderStyle = lipgloss.NewStyle().Faint(true)
	input.SetValue(value)
	input.Placeholder = placeholder
	if echoPassword {
		input.EchoMode = textinput.EchoPassword
	}
	return formField{label: label, input: input}
}

func (m Model) isSelectable(kind rowKind) bool {
	return !m.readOnly || (kind != rowHost && kind != rowUsername)
}

func (m Model) segmentModified(segment string) bool {
	return slices.Contains(m.settings.SkipSegments, segment) != slices.Contains(m.diskSettings.SkipSegments, segment)
}

func (m Model) skipSegmentsModified() bool {
	return slices.ContainsFunc(skipSegmentTypes, m.segmentModified)
}

func (m *Model) stepCursor(from, step int) {
	for i := from; i >= 0 && i < len(m.rows); i += step {
		if m.isSelectable(m.rows[i]) {
			m.cursor = i
			return
		}
	}
}

func (m *Model) updateKeys() {
	browsing := m.formKind == formNone
	inForm := m.formKind != formNone
	authenticated := m.session != nil
	m.keyMap.Up.SetEnabled(browsing)
	m.keyMap.Down.SetEnabled(browsing)
	m.keyMap.Top.SetEnabled(browsing)
	m.keyMap.Bottom.SetEnabled(browsing)
	m.keyMap.Select.SetEnabled(browsing && !m.inSegments)
	m.keyMap.Toggle.SetEnabled(browsing && m.inSegments)
	m.keyMap.Back.SetEnabled(browsing && (m.inSegments || authenticated))
	m.keyMap.Close.SetEnabled(browsing && authenticated)
	m.keyMap.NextField.SetEnabled(inForm && len(m.fields) > 1)
	m.keyMap.Submit.SetEnabled(inForm)
	if m.formKind == formDevice {
		m.keyMap.Submit.SetHelp("enter", "save")
	} else {
		m.keyMap.Submit.SetHelp("enter", "submit")
	}
	m.keyMap.Cancel.SetEnabled(inForm)
	m.keyMap.ShowHelp.SetEnabled(browsing && !m.help.ShowAll)
	m.keyMap.CloseHelp.SetEnabled(browsing && m.help.ShowAll)
	m.keyMap.Quit.SetEnabled(browsing)
	m.keyMap.ForceQuit.SetEnabled(true)
}

func (m *Model) rebuildRows() {
	rows := []rowKind{rowHost, rowUsername, rowDevice, rowSkipSegments}
	if m.session == nil {
		rows = append(rows, rowLogin)
	} else {
		rows = append(rows, rowReauth, rowLogout)
	}
	m.rows = rows
	if m.cursor >= len(m.rows) || !m.isSelectable(m.rows[m.cursor]) {
		m.stepCursor(min(m.cursor, len(m.rows)-1), -1)
		if m.cursor >= len(m.rows) || !m.isSelectable(m.rows[m.cursor]) {
			m.stepCursor(0, 1)
		}
	}
}

func (m *Model) resetCursor() {
	if m.session != nil {
		m.stepCursor(0, 1)
		return
	}
	target := rowLogin
	switch {
	case m.settings.Host == "" && m.isSelectable(rowHost):
		target = rowHost
	case m.settings.Username == "" && m.isSelectable(rowUsername):
		target = rowUsername
	}
	if idx := slices.Index(m.rows, target); idx >= 0 {
		m.cursor = idx
		return
	}
	m.stepCursor(0, 1)
}

func (m *Model) focusField(index int) tea.Cmd {
	for i := range m.fields {
		m.fields[i].input.Blur()
	}
	m.fieldFocus = index
	return m.fields[index].input.Focus()
}

func (m *Model) resizeFields() {
	if m.width <= 0 {
		return
	}
	w := max(10, min(m.width-8, 72))
	for i := range m.fields {
		m.fields[i].input.Width = w
	}
}

func (m *Model) openForm(kind formKind, fields []formField, focus int) tea.Cmd {
	m.formKind = kind
	m.fields = fields
	m.help.ShowAll = false
	m.status = ""
	m.resizeFields()
	m.updateKeys()
	return m.focusField(focus)
}

func (m *Model) openAccountForm(focus int) tea.Cmd {
	return m.openForm(formAccount, []formField{
		newField("Host", m.settings.Host, "https://jellyfin.example.com", false),
		newField("Username", m.settings.Username, "username", false),
		newField("Password", "", "password", true),
	}, focus)
}

func (m *Model) clearForm() {
	m.formKind = formNone
	m.fields = nil
	m.fieldFocus = 0
	m.updateKeys()
}

func (m *Model) Open() {
	m.inSegments = false
	m.segmentCursor = 0
	m.confirmLogout = false
	m.status = ""
	m.err = nil
	m.clearForm()
	m.rebuildRows()
	m.resetCursor()
}

func (m *Model) SetUnauthorized(err error) {
	if cleared, clearErr := clearAuthState(m.state, m.statePath, nil, false); clearErr == nil {
		m.state = cleared
	} else {
		slog.Warn("failed to clear auth state", "err", clearErr)
		m.state.Token = ""
		m.state.UserID = ""
	}
	m.session = nil
	m.busy = false
	m.inSegments = false
	m.segmentCursor = 0
	m.confirmLogout = false
	m.status = ""
	m.err = err
	m.clearForm()
	m.rebuildRows()
	m.resetCursor()
}

func newModel(session *Session, currentSettings settings, currentState state, readOnly bool, clientVersion, configPath, statePath string, initialErr error) Model {
	diskSettings := currentSettings
	diskSettings.SkipSegments = slices.Clone(currentSettings.SkipSegments)
	autoLogin := session == nil && initialErr == nil && currentSettings.Host != "" && currentSettings.Username != "" && currentSettings.PasswordFile != ""
	m := Model{
		session:       session,
		settings:      currentSettings,
		diskSettings:  diskSettings,
		state:         currentState,
		readOnly:      readOnly,
		hostname:      resolveDevice(""),
		clientVersion: clientVersion,
		configPath:    configPath,
		statePath:     statePath,
		keyMap: keyMap{
			Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
			Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
			Top:       key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g/home", "top")),
			Bottom:    key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G/end", "bottom")),
			Select:    key.NewBinding(key.WithKeys("enter", " "), key.WithHelp("enter/space", "select")),
			Toggle:    key.NewBinding(key.WithKeys("enter", " "), key.WithHelp("enter/space", "toggle")),
			Back:      key.NewBinding(key.WithKeys("esc", "backspace"), key.WithHelp("esc", "back")),
			Close:     key.NewBinding(key.WithKeys(","), key.WithHelp(",", "close")),
			NextField: key.NewBinding(key.WithKeys("tab", "shift+tab", "up", "down"), key.WithHelp("tab/↑/↓", "next field")),
			Submit:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "submit")),
			Cancel:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
			ShowHelp:  key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
			CloseHelp: key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "close help")),
			Quit:      key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "quit")),
			ForceQuit: key.NewBinding(key.WithKeys("ctrl+c")),
		},
		help:      help.New(),
		spinner:   spinner.New(spinner.WithSpinner(spinner.Dot)),
		busy:      autoLogin,
		autoLogin: autoLogin,
		err:       initialErr,
	}
	if autoLogin {
		m.status = "Authenticating..."
	}
	m.rebuildRows()
	m.resetCursor()
	m.updateKeys()
	return m
}
