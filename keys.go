package main

import (
	"github.com/charmbracelet/bubbles/key"
	"github.com/hacel/jfsh/internal/jellyfin"
)

// KeyMap defines keybindings. It satisfies to the help.KeyMap interface, which is used to render the menu.
type KeyMap struct {
	// Keybindings used when browsing the list.
	CursorUp      key.Binding
	CursorDown    key.Binding
	PageUp        key.Binding
	PageDown      key.Binding
	NextTab       key.Binding
	PrevTab       key.Binding
	GoToStart     key.Binding
	GoToEnd       key.Binding
	Search        key.Binding
	ClearSearch   key.Binding
	Filter        key.Binding
	ClearFilter   key.Binding
	Select        key.Binding
	Back          key.Binding
	ToggleWatched key.Binding
	Refresh       key.Binding
	Config        key.Binding

	// Keybindings used when searching.
	CancelWhileSearching key.Binding
	AcceptWhileSearching key.Binding

	// Keybindings used when filtering.
	CancelWhileFiltering key.Binding
	AcceptWhileFiltering key.Binding

	// Help toggle keybindings.
	ShowFullHelp  key.Binding
	CloseFullHelp key.Binding

	// The quit keybinding. This won't be caught when searching.
	Quit key.Binding

	// The quit-no-matter-what keybinding. This will be caught when searching.
	ForceQuit key.Binding
}

func defaultKeyMap() KeyMap {
	return KeyMap{
		// Browsing.
		CursorUp: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		CursorDown: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("pgup", "b", "u"),
			key.WithHelp("pgup/b/u", "page up"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("pgdown", "f", "d"),
			key.WithHelp("pgdn/f/d", "page down"),
		),
		PrevTab: key.NewBinding(
			key.WithKeys("left", "h"),
			key.WithHelp("←/h", "prev tab"),
		),
		NextTab: key.NewBinding(
			key.WithKeys("right", "l"),
			key.WithHelp("→/l", "next tab"),
		),
		GoToStart: key.NewBinding(
			key.WithKeys("home", "g"),
			key.WithHelp("g/home", "go to start"),
		),
		GoToEnd: key.NewBinding(
			key.WithKeys("end", "G"),
			key.WithHelp("G/end", "go to end"),
		),
		Search: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "search"),
		),
		ClearSearch: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "clear"),
		),
		Filter: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "filter"),
		),
		ClearFilter: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "clear"),
		),
		Select: key.NewBinding(
			key.WithKeys("enter", " "),
			key.WithHelp("enter", "select"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc", "backspace"),
			key.WithHelp("esc", "back"),
			key.WithDisabled(),
		),
		ToggleWatched: key.NewBinding(
			key.WithKeys("w"),
			key.WithHelp("w", "toggle watched"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Config: key.NewBinding(
			key.WithKeys(","),
			key.WithHelp(",", "config"),
		),

		// Searching.
		CancelWhileSearching: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		AcceptWhileSearching: key.NewBinding(
			key.WithKeys("enter", "tab", "shift+tab", "ctrl+k", "up", "ctrl+j", "down"),
			key.WithHelp("enter", "apply"),
		),

		// Filtering.
		CancelWhileFiltering: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "cancel"),
		),
		AcceptWhileFiltering: key.NewBinding(
			key.WithKeys("enter", "tab", "shift+tab", "ctrl+k", "up", "ctrl+j", "down"),
			key.WithHelp("enter", "apply"),
		),

		// Toggle help.
		ShowFullHelp: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		CloseFullHelp: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "close help"),
		),

		// Quitting.
		Quit: key.NewBinding(
			key.WithKeys("q"),
			key.WithHelp("q", "quit"),
		),
		ForceQuit: key.NewBinding(key.WithKeys("ctrl+c")),
	}
}

// FullHelp satisifies the help.KeyMap interface.
func (k KeyMap) FullHelp() [][]key.Binding {
	return append(
		[][]key.Binding{},
		[]key.Binding{
			k.CursorUp,
			k.CursorDown,
			k.PageUp,
			k.PageDown,
			k.GoToStart,
			k.GoToEnd,
		},
		[]key.Binding{
			k.NextTab,
			k.PrevTab,
			k.Refresh,
			k.Select,
			k.Search,
			k.ClearSearch,
			k.Filter,
			k.ClearFilter,
		},
		[]key.Binding{
			k.ToggleWatched,
			k.Config,
			k.Back,
			k.Quit,
			k.CloseFullHelp,
		})
}

// ShortHelp satisifies the help.KeyMap interface.
func (k KeyMap) ShortHelp() []key.Binding {
	return []key.Binding{
		k.Back,
		k.ToggleWatched,
		k.Config,

		k.Search,
		k.ClearSearch,
		k.CancelWhileSearching,
		k.AcceptWhileSearching,

		k.Filter,
		k.ClearFilter,
		k.CancelWhileFiltering,
		k.AcceptWhileFiltering,

		k.ShowFullHelp,
		k.Quit,
	}
}

// updateKeys handles enabling and disabling of all keybinds based on UI state
func (m *model) updateKeys() {
	for _, b := range []*key.Binding{
		&m.keyMap.CursorUp, &m.keyMap.CursorDown,
		&m.keyMap.PageUp, &m.keyMap.PageDown,
		&m.keyMap.NextTab, &m.keyMap.PrevTab,
		&m.keyMap.GoToStart, &m.keyMap.GoToEnd,
		&m.keyMap.Search, &m.keyMap.ClearSearch,
		&m.keyMap.Filter, &m.keyMap.ClearFilter,
		&m.keyMap.Select, &m.keyMap.Back,
		&m.keyMap.ToggleWatched, &m.keyMap.Refresh,
		&m.keyMap.Config,
		&m.keyMap.CancelWhileSearching, &m.keyMap.AcceptWhileSearching,
		&m.keyMap.CancelWhileFiltering, &m.keyMap.AcceptWhileFiltering,
		&m.keyMap.ShowFullHelp, &m.keyMap.CloseFullHelp,
		&m.keyMap.Quit, &m.keyMap.ForceQuit,
	} {
		b.SetEnabled(false)
	}

	switch {
	case m.playing != nil:
		return

	case m.configOpen:
		m.keyMap.ForceQuit.SetEnabled(true)
		return

	case m.filterInput.Focused():
		m.keyMap.CancelWhileFiltering.SetEnabled(true)
		m.keyMap.AcceptWhileFiltering.SetEnabled(true)
		m.keyMap.ForceQuit.SetEnabled(true)
		return

	case m.currentTab == Search && m.searchInput.Focused():
		m.keyMap.CancelWhileSearching.SetEnabled(true)
		m.keyMap.AcceptWhileSearching.SetEnabled(true)
		m.keyMap.ForceQuit.SetEnabled(true)
		return
	}

	hasItem := m.currentItem >= 0 && m.currentItem < len(m.items)
	m.keyMap.CursorUp.SetEnabled(true)
	m.keyMap.CursorDown.SetEnabled(true)
	m.keyMap.PageUp.SetEnabled(true)
	m.keyMap.PageDown.SetEnabled(true)
	m.keyMap.GoToStart.SetEnabled(true)
	m.keyMap.GoToEnd.SetEnabled(true)
	m.keyMap.Select.SetEnabled(hasItem)
	m.keyMap.ToggleWatched.SetEnabled(hasItem && !jellyfin.IsContainer(m.items[m.currentItem]))
	m.keyMap.Refresh.SetEnabled(true)
	m.keyMap.Config.SetEnabled(true)
	m.keyMap.ShowFullHelp.SetEnabled(!m.help.ShowAll)
	m.keyMap.CloseFullHelp.SetEnabled(m.help.ShowAll)
	m.keyMap.Quit.SetEnabled(true)
	m.keyMap.ForceQuit.SetEnabled(true)

	switch {
	case len(m.navStack) > 0:
		m.keyMap.Filter.SetEnabled(true)
		m.keyMap.ClearFilter.SetEnabled(m.filterActive)
		m.keyMap.Back.SetEnabled(true)
	case m.currentTab != Search:
		m.keyMap.NextTab.SetEnabled(true)
		m.keyMap.PrevTab.SetEnabled(true)
		m.keyMap.Filter.SetEnabled(true)
		m.keyMap.ClearFilter.SetEnabled(m.filterActive)
	default:
		m.keyMap.NextTab.SetEnabled(true)
		m.keyMap.PrevTab.SetEnabled(true)
		m.keyMap.Search.SetEnabled(true)
		m.keyMap.ClearSearch.SetEnabled(m.searchInput.Value() != "")
	}
}
