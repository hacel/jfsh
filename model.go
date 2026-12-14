package main

import (
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hacel/jfsh/internal/config"
	"github.com/hacel/jfsh/internal/jellyfin"
)

type tab int

const (
	Resume tab = iota
	NextUp
	RecentlyAdded
	Libraries
	Search
	ResumeTabName        = "Resume"
	NextUpTabName        = "Next Up"
	RecentlyAddedTabName = "Recently Added"
	LibrariesTabName     = "Libraries"
	SearchTabName        = "Search"
)

type navFrame struct {
	item         jellyfin.Item
	items        []jellyfin.Item
	cursor       int
	filter       string
	filterActive bool
}

type model struct {
	keyMap KeyMap
	help   help.Model

	width  int
	height int

	session *config.Session

	currentTab  tab
	searchInput textinput.Model

	items       []jellyfin.Item
	allItems    []jellyfin.Item
	currentItem int

	filterActive bool
	filterInput  textinput.Model

	navStack []navFrame

	playing    *jellyfin.Item
	config     config.Model
	configOpen bool

	err      error
	spinner  spinner.Model
	loading  bool
	fetchSeq int
}

func (m model) itemText(item jellyfin.Item) (string, string) {
	if len(m.navStack) > 0 && jellyfin.IsEpisode(item) {
		return jellyfin.GetEpisodeTitle(item), jellyfin.GetEpisodeDescription(item)
	}
	return jellyfin.GetItemTitle(item), jellyfin.GetItemDescription(item)
}

func initialModel(session *config.Session, cfg config.Model) model {
	searchInput := textinput.New()
	searchInput.Prompt = "Search: "
	searchInput.Width = 40

	filterInput := textinput.New()
	filterInput.Prompt = "Filter: "
	filterInput.Width = 40

	m := model{
		keyMap:      defaultKeyMap(),
		help:        help.New(),
		session:     session,
		searchInput: searchInput,
		filterInput: filterInput,
		config:      cfg,
		configOpen:  session == nil,
		spinner:     spinner.New(spinner.WithSpinner(spinner.Dot)),
		loading:     session != nil,
	}
	m.updateKeys()
	return m
}

func (m model) Init() tea.Cmd {
	if m.session == nil {
		return m.config.Init()
	}
	// Init has a value receiver, so start at -1 so fetchItems increments to 0 to match the live model.
	m.fetchSeq = -1
	return tea.Batch(
		m.fetchItems(cursorReset),
		m.spinner.Tick,
	)
}
