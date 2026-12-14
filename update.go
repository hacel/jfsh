package main

import (
	"errors"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hacel/jfsh/internal/config"
	"github.com/hacel/jfsh/internal/jellyfin"
	"github.com/hacel/jfsh/internal/mpv"
)

type playbackStopped struct {
	err error
}

func (m *model) playItem() tea.Cmd {
	session := m.session
	item := m.items[m.currentItem]
	if jellyfin.IsEpisode(item) {
		return func() tea.Msg {
			// get all episodes of the series and find the index of selected episode
			items, err := session.Client.GetEpisodes(item)
			if err != nil {
				return err
			}
			idx := slices.IndexFunc(items, func(i jellyfin.Item) bool {
				return item.GetId() == i.GetId()
			})
			idx = max(0, idx) // sanity check
			if err := mpv.Play(session, items, idx); err != nil {
				return playbackStopped{err}
			}
			return playbackStopped{nil}
		}
	}
	return func() tea.Msg {
		if len(item.GetMediaStreams()) == 0 {
			full, err := session.Client.GetItem(item.GetId(), session.UserID)
			if err != nil {
				return playbackStopped{err}
			}
			item = full
		}
		if err := mpv.Play(session, []jellyfin.Item{item}, 0); err != nil {
			return playbackStopped{err}
		}
		return playbackStopped{nil}
	}
}

type toggleWatchedResult struct {
	err error
}

func (m *model) toggleWatchedStatus() tea.Cmd {
	m.loading = true
	session := m.session
	item := m.items[m.currentItem]
	if jellyfin.Watched(item) {
		return func() tea.Msg {
			if err := session.Client.MarkAsUnwatched(item); err != nil {
				return toggleWatchedResult{err}
			}
			return toggleWatchedResult{nil}
		}
	} else {
		return func() tea.Msg {
			if err := session.Client.MarkAsWatched(item); err != nil {
				return toggleWatchedResult{err}
			}
			return toggleWatchedResult{nil}
		}
	}
}

type cursorMode int

const (
	cursorKeep cursorMode = iota
	cursorReset
	cursorFirstUnwatched
)

type fetchItemsResult struct {
	items      []jellyfin.Item
	err        error
	cursorMode cursorMode
	seq        int
}

func (m *model) fetchItems(mode cursorMode) tea.Cmd {
	if m.session == nil {
		return nil
	}
	m.loading = true
	m.fetchSeq++
	seq := m.fetchSeq
	session := m.session
	if len(m.navStack) > 0 {
		current := m.navStack[len(m.navStack)-1].item
		return func() tea.Msg {
			switch {
			case jellyfin.IsSeries(current):
				seasons, err := session.Client.GetSeasons(current, session.UserID)
				if err != nil {
					return fetchItemsResult{err: err, cursorMode: mode, seq: seq}
				}
				if len(seasons) > 1 {
					return fetchItemsResult{items: seasons, cursorMode: mode, seq: seq}
				}
				if len(seasons) == 1 {
					items, err := session.Client.GetEpisodes(seasons[0])
					return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
				}
				items, err := session.Client.GetEpisodes(current)
				return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
			case jellyfin.IsSeason(current):
				items, err := session.Client.GetEpisodes(current)
				return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
			default:
				items, err := session.Client.GetLibraryItems(current, session.UserID)
				return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
			}
		}
	}
	switch m.currentTab {
	case Resume:
		return func() tea.Msg {
			items, err := session.Client.GetResume(session.UserID)
			return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
		}
	case NextUp:
		return func() tea.Msg {
			items, err := session.Client.GetNextUp()
			return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
		}
	case RecentlyAdded:
		return func() tea.Msg {
			items, err := session.Client.GetRecentlyAdded()
			return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
		}
	case Libraries:
		return func() tea.Msg {
			items, err := session.Client.GetLibraries(session.UserID)
			return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
		}
	case Search:
		query := m.searchInput.Value()
		return func() tea.Msg {
			if query == "" {
				return fetchItemsResult{cursorMode: mode, seq: seq}
			}
			items, err := session.Client.Search(query)
			return fetchItemsResult{items: items, err: err, cursorMode: mode, seq: seq}
		}
	default:
		panic("oops, selected tab is not in switch statement")
	}
}

func (m *model) applyFilter() {
	if !m.filterActive || m.filterInput.Value() == "" {
		m.items = m.allItems
		if m.currentItem >= len(m.items) {
			m.currentItem = max(0, len(m.items)-1)
		}
		return
	}

	filterText := strings.ToLower(m.filterInput.Value())
	var filtered []jellyfin.Item

	for _, item := range m.allItems {
		title, desc := m.itemText(item)
		if strings.Contains(strings.ToLower(title), filterText) || strings.Contains(strings.ToLower(desc), filterText) {
			filtered = append(filtered, item)
		}
	}

	m.items = filtered
	if m.currentItem >= len(m.items) {
		m.currentItem = max(0, len(m.items)-1)
	}
}

func (m *model) updateConfig(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.config, cmd = m.config.Update(msg)
	return cmd
}

func (m *model) clearItems() {
	m.items = nil
	m.allItems = nil
	m.currentItem = 0
	m.filterActive = false
	m.filterInput.SetValue("")
	m.filterInput.Blur()
}

func (m *model) resetSession() {
	m.session = nil
	m.clearItems()
	m.searchInput.SetValue("")
	m.searchInput.Blur()
	m.navStack = nil
	m.playing = nil
	m.loading = false
	m.fetchSeq++
	m.err = nil
	m.configOpen = true
	m.updateKeys()
}

func (m *model) handleUnauthorized(err error) bool {
	if !errors.Is(err, jellyfin.ErrUnauthorized) {
		return false
	}
	m.config.SetUnauthorized(errors.New("session expired — please log in again"))
	m.resetSession()
	return true
}

// Update handles msg and restarts the spinner when that starts a load. The tick
// chain ends while nothing is loading, since every tick redraws the whole view.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.update(msg)
	if next := updated.(model); !m.loading && next.loading {
		cmd = tea.Batch(cmd, next.spinner.Tick)
	}
	return updated, cmd
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case error:
		if m.handleUnauthorized(msg) {
			return m, nil
		}
		m.err = msg
		return m, nil

	case playbackStopped:
		if m.handleUnauthorized(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
		}
		m.playing = nil
		m.updateKeys()
		return m, m.fetchItems(cursorKeep)

	case toggleWatchedResult:
		m.loading = false
		if m.session == nil || m.handleUnauthorized(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
		}
		return m, m.fetchItems(cursorKeep)

	case fetchItemsResult:
		if m.session == nil || msg.seq != m.fetchSeq {
			return m, nil
		}
		m.loading = false
		if m.handleUnauthorized(msg.err) {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			m.updateKeys()
			return m, nil
		}
		m.err = nil
		m.allItems = msg.items
		if msg.cursorMode != cursorKeep {
			m.filterInput.SetValue("")
			m.filterActive = false
		}
		switch msg.cursorMode {
		case cursorReset:
			m.currentItem = 0
		case cursorFirstUnwatched:
			m.currentItem = 0
			for i, item := range msg.items {
				if jellyfin.Watched(item) {
					continue
				}
				if jellyfin.IsSeason(item) && item.GetIndexNumber() == 0 {
					continue
				}
				m.currentItem = i
				break
			}
		}
		m.applyFilter()
		m.updateKeys()
		return m, nil

	case config.ClosedMsg:
		m.configOpen = false
		m.updateKeys()
		return m, nil

	case config.LoggedOutMsg:
		m.resetSession()
		return m, nil

	case config.SessionUpdatedMsg:
		wasLoggedOut := m.session == nil
		m.session = msg.Session
		if wasLoggedOut {
			m.configOpen = false
		}
		if wasLoggedOut || msg.Reload {
			m.clearItems()
			m.navStack = nil
			m.err = nil
			m.updateKeys()
			return m, m.fetchItems(cursorReset)
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, m.updateConfig(msg)

	case spinner.TickMsg:
		var cmds []tea.Cmd
		if m.loading {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}
		if m.configOpen {
			cmds = append(cmds, m.updateConfig(msg))
		}
		return m, tea.Batch(cmds...)

	case tea.KeyMsg:
		if key.Matches(msg, m.keyMap.ForceQuit) {
			return m, tea.Quit
		}

		if m.configOpen {
			return m, m.updateConfig(msg)
		}

		if m.searchInput.Focused() {
			switch {
			case key.Matches(msg, m.keyMap.CancelWhileSearching):
				m.searchInput.Blur()
				m.updateKeys()
				return m, nil
			case key.Matches(msg, m.keyMap.AcceptWhileSearching):
				m.searchInput.Blur()
				m.clearItems()
				m.updateKeys()
				return m, m.fetchItems(cursorReset)
			}
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			return m, cmd
		}

		if m.filterInput.Focused() {
			switch {
			case key.Matches(msg, m.keyMap.CancelWhileFiltering):
				m.filterInput.Blur()
				m.filterInput.SetValue("")
				m.filterActive = false
				m.applyFilter()
				m.updateKeys()
				return m, nil
			case key.Matches(msg, m.keyMap.AcceptWhileFiltering):
				m.filterInput.Blur()
				m.updateKeys()
				return m, nil
			}
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.applyFilter()
			return m, cmd
		}

		switch {
		case key.Matches(msg, m.keyMap.CursorUp):
			if m.currentItem > 0 {
				m.currentItem--
			}
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.CursorDown):
			if m.currentItem < len(m.items)-1 {
				m.currentItem++
			}
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.PageUp):
			jump := m.height / 5
			m.currentItem = max(0, m.currentItem-jump)
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.PageDown):
			jump := m.height / 5
			m.currentItem = min(len(m.items)-1, m.currentItem+jump)
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.GoToEnd):
			m.currentItem = len(m.items) - 1
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.GoToStart):
			m.currentItem = 0
			m.updateKeys()
			return m, nil

		case key.Matches(msg, m.keyMap.NextTab):
			if m.currentTab < Search {
				m.currentTab++
			} else {
				m.currentTab = 0
			}
			m.clearItems()
			m.err = nil
			m.updateKeys()
			return m, m.fetchItems(cursorReset)
		case key.Matches(msg, m.keyMap.PrevTab):
			if m.currentTab > 0 {
				m.currentTab--
			} else {
				m.currentTab = Search
			}
			m.clearItems()
			m.err = nil
			m.updateKeys()
			return m, m.fetchItems(cursorReset)

		case key.Matches(msg, m.keyMap.Search):
			m.searchInput.Focus()
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.ClearSearch):
			m.searchInput.SetValue("")
			m.clearItems()
			m.err = nil
			m.updateKeys()
			return m, m.fetchItems(cursorReset)

		case key.Matches(msg, m.keyMap.Filter):
			m.filterActive = true
			m.filterInput.Focus()
			m.updateKeys()
			return m, nil
		case key.Matches(msg, m.keyMap.ClearFilter):
			m.filterInput.SetValue("")
			m.filterActive = false
			m.applyFilter()
			m.updateKeys()
			return m, nil

		case key.Matches(msg, m.keyMap.Select):
			item := m.items[m.currentItem]
			if jellyfin.IsContainer(item) {
				m.navStack = append(m.navStack, navFrame{
					item:         item,
					items:        m.allItems,
					cursor:       m.currentItem,
					filter:       m.filterInput.Value(),
					filterActive: m.filterActive,
				})
				m.clearItems()
				m.err = nil
				m.updateKeys()
				mode := cursorReset
				if jellyfin.IsSeries(item) || jellyfin.IsSeason(item) {
					mode = cursorFirstUnwatched
				}
				return m, m.fetchItems(mode)
			}
			m.playing = &item
			m.updateKeys()
			return m, m.playItem()

		case key.Matches(msg, m.keyMap.Back):
			top := m.navStack[len(m.navStack)-1]
			m.navStack = m.navStack[:len(m.navStack)-1]
			m.allItems = top.items
			m.currentItem = top.cursor
			m.filterActive = top.filterActive
			m.filterInput.SetValue(top.filter)
			m.filterInput.Blur()
			m.err = nil
			m.applyFilter()
			m.updateKeys()
			return m, m.fetchItems(cursorKeep)

		case key.Matches(msg, m.keyMap.ShowFullHelp):
			m.help.ShowAll = !m.help.ShowAll
			m.updateKeys()
			return m, nil

		case key.Matches(msg, m.keyMap.CloseFullHelp):
			m.help.ShowAll = !m.help.ShowAll
			m.updateKeys()
			return m, nil

		case key.Matches(msg, m.keyMap.ToggleWatched):
			return m, m.toggleWatchedStatus()

		case key.Matches(msg, m.keyMap.Refresh):
			return m, m.fetchItems(cursorKeep)

		case key.Matches(msg, m.keyMap.Config):
			m.configOpen = true
			m.config.Open()
			m.updateKeys()
			return m, nil

		case key.Matches(msg, m.keyMap.Quit):
			return m, tea.Quit
		default:
			return m, nil
		}
	default:
		if m.configOpen {
			return m, m.updateConfig(msg)
		}
		return m, nil
	}
}
