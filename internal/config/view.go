package config

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hacel/jfsh/internal/jellyfin"
)

var (
	pinkColor       = lipgloss.Color("#923FAD")
	brightPinkColor = lipgloss.Color("#B266D4")
	errColor        = lipgloss.Color("#aa0000")
	textColor       = lipgloss.AdaptiveColor{Light: "#1a1a1a", Dark: "#ddd"}
	dimTextColor    = lipgloss.AdaptiveColor{Light: "#A49FA5", Dark: "#777"}

	headerStyle       = lipgloss.NewStyle().Margin(1, 1, 1, 1).Padding(0, 2).Foreground(lipgloss.Color("#ddd")).Background(pinkColor)
	spinnerStyle      = lipgloss.NewStyle().Margin(1, 0, 1, 1).Foreground(brightPinkColor)
	headerNoticeStyle = lipgloss.NewStyle().Margin(1, 1, 1, 1).Foreground(dimTextColor)
	headerAccentStyle = lipgloss.NewStyle().Margin(1, 1, 1, 1).Foreground(pinkColor)
	errStyle          = lipgloss.NewStyle().Foreground(errColor)

	titleStyle = lipgloss.NewStyle().Margin(0, 0, 0, 1).Padding(0, 0, 0, 2).Foreground(textColor)
	descStyle  = titleStyle.Margin(0, 0, 1, 1).Foreground(dimTextColor)

	currentTitleStyle = lipgloss.NewStyle().
				Margin(0, 0, 0, 1).
				Padding(0, 0, 0, 1).
				Foreground(brightPinkColor).
				Border(lipgloss.NormalBorder(), false, false, false, true).
				BorderForeground(brightPinkColor).
				Bold(true)
	currentDescStyle = currentTitleStyle.Margin(0, 0, 1, 1).Foreground(pinkColor).UnsetBold()

	scrollbarStyle      = lipgloss.NewStyle().Foreground(dimTextColor)
	scrollbarThumbStyle = lipgloss.NewStyle().Foreground(pinkColor)
)

type listItem struct {
	title  string
	desc   string
	dimmed bool
}

func renderList(items []listItem, cursor, width, height int) string {
	itemsPerPage := len(items)
	firstItem, lastItem := 0, len(items)
	if height > 0 {
		itemsPerPage = max(height/3, 1)
		firstItem = max(cursor-itemsPerPage/2, 0)
		if firstItem > len(items)-itemsPerPage {
			firstItem = max(len(items)-itemsPerPage, 0)
		}
		lastItem = min(firstItem+itemsPerPage, len(items))
	}

	var itemViews []string
	for i := firstItem; i < lastItem; i++ {
		title := items[i].title
		desc := items[i].desc
		if width > 6 {
			title = ansi.Truncate(title, width-6, "…")
			desc = ansi.Truncate(desc, width-6, "…")
		}
		if i == cursor {
			title = currentTitleStyle.Render(title)
			desc = currentDescStyle.Render(desc)
		} else {
			if items[i].dimmed {
				title = titleStyle.Foreground(dimTextColor).Render(title)
			} else {
				title = titleStyle.Render(title)
			}
			desc = descStyle.Render(desc)
		}
		itemViews = append(itemViews, title, desc)
	}

	listContent := lipgloss.JoinVertical(lipgloss.Left, itemViews...)
	if height <= 0 {
		return listContent
	}
	if width > 2 {
		listContent = lipgloss.NewStyle().Width(width - 2).Render(listContent)
	}

	scrollbarLines := make([]string, height)
	if len(items) > itemsPerPage {
		thumbPosition := int(math.Round(float64(cursor) / float64(len(items)-1) * float64(height-1)))
		for i := range height {
			if i == thumbPosition {
				scrollbarLines[i] = scrollbarThumbStyle.Render("█")
			} else {
				scrollbarLines[i] = scrollbarStyle.Render("│")
			}
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, listContent, lipgloss.JoinVertical(lipgloss.Left, scrollbarLines...))
}

func (m Model) View() string {
	var sections []string
	availHeight := m.height

	if m.err != nil {
		v := ansi.Wordwrap(errStyle.Render("Error: "+m.err.Error()), m.width, "")
		sections = append(sections, v)
		availHeight -= lipgloss.Height(v)
	}

	headerTitle := "Config"
	var noteText string
	noteAccent := false
	switch {
	case m.formKind == formDevice:
		headerTitle = "Device"
		if m.hostname != "" {
			noteText = "Leave blank for " + m.hostname
		}
	case m.formKind == formAccount:
		headerTitle = "Account"
		if m.busy {
			noteText = m.status
			noteAccent = true
		}
	case m.formKind == formPassword:
		headerTitle = "Log in"
		if m.session != nil {
			headerTitle = "Re-authenticate"
		}
		if m.busy {
			noteText = m.status
			noteAccent = true
		} else {
			noteText = fmt.Sprintf("%s @ %s", m.settings.Username, m.settings.Host)
		}
	default:
		if m.inSegments {
			headerTitle = "Skip Segments"
		}
		switch {
		case m.busy, m.status != "":
			noteText = m.status
			noteAccent = true
		case m.readOnly && (m.settings.Device != m.diskSettings.Device || m.skipSegmentsModified()):
			noteText = "Read-only · modified for session"
			noteAccent = true
		case m.readOnly:
			noteText = "Read-only config"
		}
	}

	headerBadge := headerStyle.Render(headerTitle)
	var spinnerView string
	if m.busy {
		spinnerView = spinnerStyle.Render(m.spinner.View())
	}
	var noteView string
	if noteText != "" {
		if m.width > 0 {
			remaining := m.width - lipgloss.Width(headerBadge) - lipgloss.Width(spinnerView) - 2
			if remaining > 0 {
				noteText = ansi.Truncate(noteText, remaining, "…")
			} else {
				noteText = ""
			}
		}
		if noteText != "" {
			if noteAccent {
				noteView = headerAccentStyle.Render(noteText)
			} else {
				noteView = headerNoticeStyle.Render(noteText)
			}
		}
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top, headerBadge, spinnerView, noteView)
	sections = append(sections, header)
	availHeight -= lipgloss.Height(header)

	helpView := lipgloss.NewStyle().Margin(0, 0, 0, 2).Render(m.help.View(m.keyMap))
	availHeight -= lipgloss.Height(helpView)

	var body string
	switch {
	case m.formKind != formNone:
		var fieldViews []string
		for i, field := range m.fields {
			if i == m.fieldFocus {
				fieldViews = append(
					fieldViews,
					currentTitleStyle.Render(field.label),
					currentDescStyle.Foreground(textColor).Render(field.input.View()),
				)
			} else {
				fieldViews = append(
					fieldViews,
					titleStyle.Render(field.label),
					descStyle.Render(field.input.View()),
				)
			}
		}
		body = lipgloss.JoinVertical(lipgloss.Left, fieldViews...)
		if availHeight > 0 {
			body = lipgloss.NewStyle().Height(availHeight).Render(body)
		}

	case m.inSegments:
		items := make([]listItem, 0, len(skipSegmentTypes))
		for _, seg := range skipSegmentTypes {
			enabled := slices.Contains(m.settings.SkipSegments, seg)
			desc := "Disabled"
			if enabled {
				desc = "Enabled"
			}
			if m.readOnly && m.segmentModified(seg) {
				desc += " (session)"
			}
			items = append(items, listItem{title: seg, desc: desc, dimmed: !enabled})
		}
		body = renderList(items, m.segmentCursor, m.width, availHeight)

	default:
		items := make([]listItem, 0, len(m.rows))
		for _, kind := range m.rows {
			var item listItem
			switch kind {
			case rowHost:
				item.title = "Host"
				item.desc = m.settings.Host
				if item.desc == "" {
					item.desc = "(not set)"
				}
				item.dimmed = !m.isSelectable(kind)
			case rowUsername:
				item.title = "Username"
				item.desc = m.settings.Username
				if item.desc == "" {
					item.desc = "(not set)"
				}
				item.dimmed = !m.isSelectable(kind)
			case rowDevice:
				item.title = "Device"
				item.desc = m.settings.Device
				if item.desc == "" {
					if m.hostname != "" {
						item.desc = m.hostname + " (hostname)"
					} else {
						item.desc = "(not set)"
					}
				}
				if m.readOnly && m.settings.Device != m.diskSettings.Device {
					item.desc += " (session)"
				}
			case rowSkipSegments:
				item.title = "Skip Segments"
				var enabled []string
				for _, seg := range skipSegmentTypes {
					if slices.Contains(m.settings.SkipSegments, seg) {
						enabled = append(enabled, seg)
					}
				}
				if len(enabled) > 0 {
					item.desc = strings.Join(enabled, ", ")
				} else {
					item.desc = "None"
				}
				if m.readOnly && m.skipSegmentsModified() {
					item.desc += " (session)"
				}
			case rowLogin:
				item.title = "Log in"
				if _, err := jellyfin.NormalizeHost(m.settings.Host); err != nil || m.settings.Username == "" {
					item.desc = "Configure host and username"
				} else if m.settings.PasswordFile != "" {
					item.desc = "Authenticate with password file"
				} else {
					item.desc = "Sign in as " + m.settings.Username
				}
			case rowReauth:
				item.title = "Re-authenticate"
				if m.settings.PasswordFile != "" {
					item.desc = "Authenticate with password file"
				} else {
					item.desc = "Refresh session for " + m.settings.Username
				}
			case rowLogout:
				item.title = "Log out"
				if m.confirmLogout {
					item.desc = "Press Enter again to confirm"
				} else {
					item.desc = "End session and clear saved token"
				}
			}
			items = append(items, item)
		}
		body = renderList(items, m.cursor, m.width, availHeight)
	}

	sections = append(sections, body, helpView)
	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}
