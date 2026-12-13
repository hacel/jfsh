package config

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hacel/jfsh/internal/jellyfin"
)

func (m *Model) applySettings(next settings) bool {
	if !m.readOnly {
		if err := writeSettings(m.configPath, next); err != nil {
			m.err = err
			m.status = ""
			return false
		}
		m.diskSettings = next
		m.diskSettings.SkipSegments = slices.Clone(next.SkipSegments)
		m.status = "Saved"
	} else {
		m.status = ""
	}
	m.settings = next
	m.err = nil
	return true
}

func (m Model) authCmd(host, username, password string) tea.Cmd {
	return func() tea.Msg {
		session, nextSettings, nextState, err := authenticateAndPersist(
			m.settings, m.state, m.readOnly, m.clientVersion, m.configPath, m.statePath,
			host, username, password,
		)
		return authResult{session: session, settings: nextSettings, state: nextState, err: err}
	}
}

func (m Model) authWithPasswordFileCmd(startup bool) tea.Cmd {
	return func() tea.Msg {
		data, err := os.ReadFile(m.settings.PasswordFile)
		if err != nil {
			return authResult{
				err:              fmt.Errorf("failed to read password file: %w", err),
				fromPasswordFile: true,
				startup:          startup,
			}
		}
		password := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
		session, nextSettings, nextState, err := authenticateAndPersist(
			m.settings, m.state, m.readOnly, m.clientVersion, m.configPath, m.statePath,
			m.settings.Host, m.settings.Username, password,
		)
		return authResult{
			session:          session,
			settings:         nextSettings,
			state:            nextState,
			err:              err,
			fromPasswordFile: true,
			startup:          startup,
		}
	}
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeFields()
		return m, nil

	case spinner.TickMsg:
		if !m.busy {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case authResult:
		m.busy = false
		m.autoLogin = false
		if msg.err != nil {
			m.err = msg.err
			m.status = ""
			if msg.fromPasswordFile && !msg.startup {
				return m, m.openForm(formPassword, []formField{newField("Password", "", "password", true)}, 0)
			}
			return m, nil
		}
		m.err = nil
		m.settings = msg.settings
		if !m.readOnly {
			m.diskSettings = msg.settings
			m.diskSettings.SkipSegments = slices.Clone(msg.settings.SkipSegments)
		}
		m.state = msg.state
		m.session = msg.session
		m.inSegments = false
		m.clearForm()
		m.rebuildRows()
		m.status = "Authenticated"
		return m, func() tea.Msg {
			return SessionUpdatedMsg{Session: msg.session, Reload: true}
		}

	case logoutResult:
		m.busy = false
		if msg.err != nil {
			m.err = msg.err
			m.status = ""
			return m, nil
		}
		m.err = nil
		m.state = msg.state
		m.session = nil
		m.inSegments = false
		m.status = "Logged out"
		m.clearForm()
		m.rebuildRows()
		m.resetCursor()
		return m, func() tea.Msg {
			return LoggedOutMsg{}
		}

	case tea.KeyMsg:
		if key.Matches(msg, m.keyMap.ForceQuit) {
			return m, tea.Quit
		}
		if m.busy {
			return m, nil
		}

		if m.formKind != formNone {
			switch msg.Type {
			case tea.KeyEsc:
				m.err = nil
				m.clearForm()
				return m, nil
			case tea.KeyTab, tea.KeyCtrlN, tea.KeyDown:
				if len(m.fields) > 1 {
					return m, m.focusField((m.fieldFocus + 1) % len(m.fields))
				}
			case tea.KeyShiftTab, tea.KeyCtrlP, tea.KeyUp:
				if len(m.fields) > 1 {
					return m, m.focusField((m.fieldFocus + len(m.fields) - 1) % len(m.fields))
				}
			case tea.KeyEnter:
				if m.fieldFocus < len(m.fields)-1 {
					return m, m.focusField(m.fieldFocus + 1)
				}
				switch m.formKind {
				case formDevice:
					nextSettings := m.settings
					nextSettings.Device = strings.TrimSpace(m.fields[0].input.Value())
					m.clearForm()
					if !m.applySettings(nextSettings) {
						return m, nil
					}
					if m.session != nil {
						nextSession, err := buildSession(m.settings, m.state, m.clientVersion)
						if err != nil {
							m.err = err
							m.status = ""
							return m, nil
						}
						m.session = nextSession
						return m, func() tea.Msg {
							return SessionUpdatedMsg{Session: nextSession}
						}
					}
					return m, nil

				case formPassword:
					m.busy = true
					m.err = nil
					m.status = "Authenticating..."
					return m, m.authCmd(m.settings.Host, m.settings.Username, m.fields[0].input.Value())

				case formAccount:
					host := m.fields[0].input.Value()
					if _, err := jellyfin.NormalizeHost(host); err != nil {
						m.err = err
						return m, nil
					}
					username := strings.TrimSpace(m.fields[1].input.Value())
					if username == "" {
						m.err = errors.New("username cannot be empty")
						return m, nil
					}
					m.busy = true
					m.err = nil
					m.status = "Authenticating..."
					return m, m.authCmd(host, username, m.fields[2].input.Value())
				}
			}
			var cmd tea.Cmd
			m.fields[m.fieldFocus].input, cmd = m.fields[m.fieldFocus].input.Update(msg)
			return m, cmd
		}

		if m.inSegments {
			switch {
			case key.Matches(msg, m.keyMap.Back):
				m.inSegments = false
				m.status = ""
				m.err = nil
				m.updateKeys()
				return m, nil
			case key.Matches(msg, m.keyMap.Close):
				m.inSegments = false
				m.status = ""
				m.updateKeys()
				return m, func() tea.Msg { return ClosedMsg{} }
			case key.Matches(msg, m.keyMap.Up):
				if m.segmentCursor > 0 {
					m.segmentCursor--
				}
				m.status = ""
			case key.Matches(msg, m.keyMap.Down):
				if m.segmentCursor < len(skipSegmentTypes)-1 {
					m.segmentCursor++
				}
				m.status = ""
			case key.Matches(msg, m.keyMap.Top):
				m.segmentCursor = 0
				m.status = ""
			case key.Matches(msg, m.keyMap.Bottom):
				m.segmentCursor = len(skipSegmentTypes) - 1
				m.status = ""
			case key.Matches(msg, m.keyMap.ShowHelp), key.Matches(msg, m.keyMap.CloseHelp):
				m.help.ShowAll = !m.help.ShowAll
				m.updateKeys()
			case key.Matches(msg, m.keyMap.Quit):
				return m, tea.Quit
			case key.Matches(msg, m.keyMap.Toggle):
				segment := skipSegmentTypes[m.segmentCursor]
				updated := slices.Clone(m.settings.SkipSegments)
				if idx := slices.Index(updated, segment); idx >= 0 {
					updated = slices.Delete(updated, idx, idx+1)
				} else {
					updated = append(updated, segment)
				}
				nextSettings := m.settings
				nextSettings.SkipSegments = updated
				if !m.applySettings(nextSettings) {
					return m, nil
				}
				if m.session != nil {
					nextSession := *m.session
					nextSession.SkipSegments = slices.Clone(updated)
					m.session = &nextSession
					return m, func() tea.Msg {
						return SessionUpdatedMsg{Session: &nextSession}
					}
				}
			}
			return m, nil
		}

		switch {
		case key.Matches(msg, m.keyMap.Back), key.Matches(msg, m.keyMap.Close):
			if key.Matches(msg, m.keyMap.Back) && m.confirmLogout {
				m.confirmLogout = false
				return m, nil
			}
			return m, func() tea.Msg { return ClosedMsg{} }
		case msg.Type == tea.KeyEsc && m.session == nil:
			return m, tea.Quit
		case key.Matches(msg, m.keyMap.Up):
			m.stepCursor(m.cursor-1, -1)
			m.confirmLogout = false
			m.status = ""
		case key.Matches(msg, m.keyMap.Down):
			m.stepCursor(m.cursor+1, 1)
			m.confirmLogout = false
			m.status = ""
		case key.Matches(msg, m.keyMap.Top):
			m.stepCursor(0, 1)
			m.confirmLogout = false
			m.status = ""
		case key.Matches(msg, m.keyMap.Bottom):
			m.stepCursor(len(m.rows)-1, -1)
			m.confirmLogout = false
			m.status = ""
		case key.Matches(msg, m.keyMap.ShowHelp), key.Matches(msg, m.keyMap.CloseHelp):
			m.help.ShowAll = !m.help.ShowAll
			m.updateKeys()
		case key.Matches(msg, m.keyMap.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keyMap.Select):
			current := m.rows[m.cursor]
			switch current {
			case rowHost, rowUsername:
				if m.readOnly {
					return m, nil
				}
				m.err = nil
				focus := 0
				if current == rowUsername {
					focus = 1
				}
				return m, m.openAccountForm(focus)

			case rowDevice:
				m.err = nil
				placeholder := "hostname"
				if m.hostname != "" {
					placeholder = m.hostname + " (hostname)"
				}
				return m, m.openForm(formDevice, []formField{
					newField("Device", m.settings.Device, placeholder, false),
				}, 0)

			case rowSkipSegments:
				m.inSegments = true
				m.segmentCursor = 0
				m.confirmLogout = false
				m.status = ""
				m.err = nil
				m.updateKeys()
				return m, nil

			case rowLogin, rowReauth:
				m.err = nil
				_, hostErr := jellyfin.NormalizeHost(m.settings.Host)
				if hostErr != nil || m.settings.Username == "" {
					if m.readOnly {
						if hostErr != nil {
							m.err = hostErr
						} else {
							m.err = errors.New("username must be set in read-only config")
						}
						return m, nil
					}
					focus := 0
					if hostErr == nil {
						focus = 1
					}
					return m, m.openAccountForm(focus)
				}
				if m.settings.PasswordFile != "" {
					m.busy = true
					m.status = "Authenticating..."
					return m, m.authWithPasswordFileCmd(false)
				}
				return m, m.openForm(formPassword, []formField{
					newField("Password", "", "password", true),
				}, 0)

			case rowLogout:
				if !m.confirmLogout {
					m.confirmLogout = true
					return m, nil
				}
				m.confirmLogout = false
				m.busy = true
				m.err = nil
				m.status = "Logging out..."
				return m, func() tea.Msg {
					nextState, err := clearAuthState(m.state, m.statePath, m.session.Client, true)
					return logoutResult{state: nextState, err: err}
				}
			}
		}
		return m, nil

	default:
		if m.formKind != formNone {
			var cmd tea.Cmd
			m.fields[m.fieldFocus].input, cmd = m.fields[m.fieldFocus].input.Update(msg)
			return m, cmd
		}
		return m, nil
	}
}

func (m Model) Init() tea.Cmd {
	if !m.autoLogin {
		return nil
	}
	return tea.Batch(m.spinner.Tick, m.authWithPasswordFileCmd(true))
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if !m.busy && next.busy {
		cmd = tea.Batch(cmd, next.spinner.Tick)
	}
	return next, cmd
}
