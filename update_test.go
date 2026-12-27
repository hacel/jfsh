package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hacel/jfsh/internal/config"
	"github.com/hacel/jfsh/internal/jellyfin"
)

func extractFetchResult(cmd tea.Cmd) (fetchItemsResult, bool) {
	if cmd == nil {
		return fetchItemsResult{}, false
	}
	res := cmd()
	if batch, ok := res.(tea.BatchMsg); ok {
		for _, c := range batch {
			if r, ok := extractFetchResult(c); ok {
				return r, true
			}
		}
		return fetchItemsResult{}, false
	}
	r, ok := res.(fetchItemsResult)
	return r, ok
}

func TestSeriesDrillDown(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/Items":
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"movie-1","Name":"Primer","Type":"Movie","ProductionYear":2004},
				{"Id":"series-multi","Name":"Breaking Bad","Type":"Series","ProductionYear":2008,"UserData":{"Key":"","UnplayedItemCount":5}},
				{"Id":"series-single","Name":"Chernobyl","Type":"Series","ProductionYear":2019,"UserData":{"Key":"","UnplayedItemCount":2}}
			]}`))
		case "/Shows/series-multi/Seasons":
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"s0","Name":"Specials","Type":"Season","SeriesId":"series-multi","IndexNumber":0,"ChildCount":2,"UserData":{"Key":"","Played":false,"UnplayedItemCount":2}},
				{"Id":"s1","Name":"Season 1","Type":"Season","SeriesId":"series-multi","IndexNumber":1,"ChildCount":7,"UserData":{"Key":"","Played":true,"UnplayedItemCount":0}},
				{"Id":"s2","Name":"Season 2","Type":"Season","SeriesId":"series-multi","IndexNumber":2,"ChildCount":13,"UserData":{"Key":"","Played":false,"UnplayedItemCount":5}}
			]}`))
		case "/Shows/series-multi/Episodes":
			if r.URL.Query().Get("seasonId") != "s2" {
				http.Error(w, "unexpected seasonId", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"e21","Name":"Seven Thirty-Seven","Type":"Episode","SeriesId":"series-multi","SeriesName":"Breaking Bad","ParentIndexNumber":2,"IndexNumber":1,"RunTimeTicks":28200000000,"UserData":{"Key":"","Played":true}},
				{"Id":"e22","Name":"Grilled","Type":"Episode","SeriesId":"series-multi","SeriesName":"Breaking Bad","ParentIndexNumber":2,"IndexNumber":2,"RunTimeTicks":28800000000,"UserData":{"Key":"","Played":false}}
			]}`))
		case "/Shows/series-single/Seasons":
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"c1","Name":"Season 1","Type":"Season","SeriesId":"series-single","IndexNumber":1,"ChildCount":5,"UserData":{"Key":"","Played":false,"UnplayedItemCount":2}}
			]}`))
		case "/Shows/series-single/Episodes":
			if r.URL.Query().Get("seasonId") != "c1" {
				http.Error(w, "unexpected seasonId", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"ce1","Name":"1:23:45","Type":"Episode","SeriesId":"series-single","SeriesName":"Chernobyl","ParentIndexNumber":1,"IndexNumber":1,"UserData":{"Key":"","Played":true}},
				{"Id":"ce2","Name":"Please Remain Calm","Type":"Episode","SeriesId":"series-single","SeriesName":"Chernobyl","ParentIndexNumber":1,"IndexNumber":2,"UserData":{"Key":"","Played":false}}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := jellyfin.NewClient(server.URL, "test", "dev-1", "0.3.0", "token")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	m := initialModel(&config.Session{Client: client, Host: server.URL, UserID: "user-1", Token: "token"}, config.Model{})
	m.width = 80
	m.height = 24
	m.currentTab = RecentlyAdded

	step := func(msg tea.Msg) {
		t.Helper()
		updated, cmd := m.Update(msg)
		m = updated.(model)
		if r, ok := extractFetchResult(cmd); ok {
			u, _ := m.Update(r)
			m = u.(model)
		}
	}

	// Verify Init() fetch matches the live model's initial fetchSeq (0).
	initRes, ok := extractFetchResult(m.Init())
	if !ok {
		t.Fatalf("expected fetchItemsResult from Init()")
	}
	u, _ := m.Update(initRes)
	m = u.(model)
	if len(m.items) != 3 {
		t.Fatalf("expected 3 items from Init(), got %d", len(m.items))
	}

	// Select Breaking Bad (index 1).
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.currentItem != 1 {
		t.Fatalf("currentItem = %d, want 1", m.currentItem)
	}

	// Forward drill-in clears items immediately and shows blank loading area (not "No items.").
	u, drillCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = u.(model)
	if len(m.items) != 0 || !m.loading {
		t.Fatalf("expected cleared items and loading=true on drill-in, got len=%d loading=%v", len(m.items), m.loading)
	}
	if strings.Contains(m.View(), "No items.") || strings.Contains(m.View(), "Primer") {
		t.Fatalf("expected blank loading view on drill-in, got:\n%s", m.View())
	}
	drillRes, ok := extractFetchResult(drillCmd)
	if !ok {
		t.Fatalf("expected fetchItemsResult on drill-in")
	}
	u, _ = m.Update(drillRes)
	m = u.(model)

	// Multi-season series shows Seasons, skips Specials, focuses Season 2 (index 2).
	if len(m.navStack) != 1 || m.currentItem != 2 || m.items[m.currentItem].GetId() != "s2" {
		t.Fatalf("expected Season 2 focused (idx 2), got stack=%d idx=%d items=%d", len(m.navStack), m.currentItem, len(m.items))
	}
	if m.keyMap.ToggleWatched.Enabled() {
		t.Fatalf("expected ToggleWatched disabled on Season row")
	}
	if !strings.Contains(m.View(), "Breaking Bad") || !strings.Contains(m.View(), "Season 2 [5]") {
		t.Fatalf("unexpected Seasons view:\n%s", m.View())
	}

	// Drill into Season 2: focuses first unwatched episode (S02E02 - Grilled) with contextual formatting.
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.navStack) != 2 || m.currentItem != 1 || m.items[m.currentItem].GetId() != "e22" {
		t.Fatalf("expected episode e22 focused (idx 1), got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}
	if !m.keyMap.ToggleWatched.Enabled() {
		t.Fatalf("expected ToggleWatched enabled on Episode row")
	}
	view := m.View()
	if !strings.Contains(view, "Breaking Bad") || !strings.Contains(view, "Season 2") || !strings.Contains(view, "S02E02 - Grilled") || !strings.Contains(view, "Runtime: 48m") {
		t.Fatalf("unexpected Season episodes view:\n%s", view)
	}

	// Filter inside Season matches contextual episode text ("s02e02").
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m.filterInput.SetValue("s02e02")
	m.applyFilter()
	if len(m.items) != 1 || m.items[0].GetId() != "e22" {
		t.Fatalf("expected filter 's02e02' to match e22, got %d items", len(m.items))
	}
	step(tea.KeyMsg{Type: tea.KeyEsc}) // cancel filter input

	// Back from Season 2 restores cursor on Season 2; Back again restores cursor on Breaking Bad.
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.navStack) != 1 || m.currentItem != 2 {
		t.Fatalf("expected Back to Seasons idx 2, got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.navStack) != 0 || m.currentItem != 1 {
		t.Fatalf("expected Back to RecentlyAdded idx 1, got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}

	// Filter Recently Added to "chernobyl", drill into single-season series, then press Esc:
	// before the background refresh returns, Recently Added snapshot + filter must appear immediately
	// without flashing Chernobyl's episode titles under Recently Added.
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m.filterInput.SetValue("chernobyl")
	m.applyFilter()
	step(tea.KeyMsg{Type: tea.KeyEnter}) // accept filter
	step(tea.KeyMsg{Type: tea.KeyEnter}) // drill into Chernobyl
	if len(m.navStack) != 1 || len(m.items) != 2 || m.currentItem != 1 || m.items[m.currentItem].GetId() != "ce2" {
		t.Fatalf("expected single-season jump to ce2 (idx 1), got stack=%d len=%d idx=%d", len(m.navStack), len(m.items), m.currentItem)
	}

	u, backCmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(model)
	view = m.View()
	if len(m.navStack) != 0 || !m.filterActive || len(m.items) != 1 || m.items[0].GetId() != "series-single" {
		t.Fatalf("expected immediate filtered snapshot on Back, got stack=%d filter=%v len=%d", len(m.navStack), m.filterActive, len(m.items))
	}
	if strings.Contains(view, "S01E01") || strings.Contains(view, "S01E02") {
		t.Fatalf("Back from single-season series flashed episode titles under Recently Added:\n%s", view)
	}
	// Stale drill-in result arriving after Back must be ignored.
	u, _ = m.Update(drillRes)
	m = u.(model)
	if len(m.items) != 1 || m.items[0].GetId() != "series-single" || !m.loading {
		t.Fatalf("stale fetchResult clobbered restored view: len=%d loading=%v", len(m.items), m.loading)
	}
	// Background refresh finishes while preserving the active filter.
	backRes, ok := extractFetchResult(backCmd)
	if !ok {
		t.Fatalf("expected background refresh fetchItemsResult on Back")
	}
	u, _ = m.Update(backRes)
	m = u.(model)
	if m.loading || !m.filterActive || len(m.items) != 1 || m.items[0].GetId() != "series-single" {
		t.Fatalf("expected background refresh to preserve filter and items, got loading=%v filter=%v len=%d", m.loading, m.filterActive, len(m.items))
	}
}

func TestLibraryBrowsing(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/UserViews":
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"lib-shows","Name":"TV Shows","Type":"CollectionFolder","CollectionType":"tvshows"},
				{"Id":"lib-home","Name":"Home Videos","Type":"CollectionFolder","CollectionType":"homevideos"},
				{"Id":"lib-music","Name":"Music","Type":"CollectionFolder","CollectionType":"music"}
			]}`))
		case "/Items":
			switch r.URL.Query().Get("parentId") {
			case "lib-shows":
				_, _ = w.Write([]byte(`{"Items":[
					{"Id":"show-1","Name":"Andor","Type":"Series","ProductionYear":2022,"UserData":{"Key":"","Played":true,"UnplayedItemCount":0}},
					{"Id":"show-2","Name":"Breaking Bad","Type":"Series","ProductionYear":2008,"UserData":{"Key":"","Played":false,"UnplayedItemCount":5}}
				]}`))
			case "lib-home":
				_, _ = w.Write([]byte(`{"Items":[
					{"Id":"folder-2025","Name":"2025","Type":"Folder","ChildCount":1}
				]}`))
			case "folder-2025":
				_, _ = w.Write([]byte(`{"Items":[
					{"Id":"vid-1","Name":"Trip","Type":"Video","RunTimeTicks":3000000000}
				]}`))
			default:
				http.NotFound(w, r)
			}
		case "/Shows/show-2/Seasons":
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"s1","Name":"Season 1","Type":"Season","SeriesId":"show-2","IndexNumber":1,"UserData":{"Key":"","Played":true,"UnplayedItemCount":0}},
				{"Id":"s2","Name":"Season 2","Type":"Season","SeriesId":"show-2","IndexNumber":2,"UserData":{"Key":"","Played":false,"UnplayedItemCount":5}}
			]}`))
		case "/Shows/show-2/Episodes":
			_, _ = w.Write([]byte(`{"Items":[
				{"Id":"ep-1","Name":"Grilled","Type":"Episode","SeriesId":"show-2","SeriesName":"Breaking Bad","ParentIndexNumber":2,"IndexNumber":1,"UserData":{"Key":"","Played":false}}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := jellyfin.NewClient(server.URL, "test", "dev-1", "0.3.0", "token")
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	m := initialModel(&config.Session{Client: client, Host: server.URL, UserID: "user-1", Token: "token"}, config.Model{})
	m.width = 90
	m.height = 24
	m.currentTab = RecentlyAdded

	step := func(msg tea.Msg) {
		t.Helper()
		updated, cmd := m.Update(msg)
		m = updated.(model)
		if r, ok := extractFetchResult(cmd); ok {
			u, _ := m.Update(r)
			m = u.(model)
		}
	}

	// Switch to Libraries tab (NextTab from RecentlyAdded).
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if m.currentTab != Libraries || len(m.items) != 2 {
		t.Fatalf("expected Libraries tab with 2 video libraries, got tab=%v len=%d", m.currentTab, len(m.items))
	}
	if m.keyMap.ToggleWatched.Enabled() {
		t.Fatalf("expected ToggleWatched disabled on Library row")
	}

	// Drill into TV Shows: starts at index 0 even though Andor is watched.
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.navStack) != 1 || m.currentItem != 0 || m.items[0].GetId() != "show-1" {
		t.Fatalf("expected cursor 0 in TV Shows library, got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}

	// Drill into Breaking Bad -> Season 2 -> Episode: 3-level breadcrumb.
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.navStack) != 2 || m.currentItem != 1 {
		t.Fatalf("expected Season 2 focused in Breaking Bad, got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}
	step(tea.KeyMsg{Type: tea.KeyEnter})
	view := m.View()
	if len(m.navStack) != 3 || !strings.Contains(view, "TV Shows") || !strings.Contains(view, "Breaking Bad") || !strings.Contains(view, "Season 2") || !strings.Contains(view, "S02E01 - Grilled") {
		t.Fatalf("unexpected 3-level drill-down view:\n%s", view)
	}

	// Back all the way to Libraries restores cursor at every level.
	step(tea.KeyMsg{Type: tea.KeyEsc})
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.navStack) != 1 || m.currentItem != 1 {
		t.Fatalf("expected cursor 1 (Breaking Bad) in TV Shows, got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}
	step(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.navStack) != 0 || m.currentItem != 0 {
		t.Fatalf("expected cursor 0 (TV Shows) in Libraries, got stack=%d idx=%d", len(m.navStack), m.currentItem)
	}

	// Drill into Home Videos -> Folder 2025 -> Video.
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if m.keyMap.ToggleWatched.Enabled() || m.items[0].GetId() != "folder-2025" {
		t.Fatalf("expected Folder row with ToggleWatched disabled")
	}
	step(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.navStack) != 2 || !m.keyMap.ToggleWatched.Enabled() || m.items[0].GetId() != "vid-1" {
		t.Fatalf("expected Video row inside folder with ToggleWatched enabled, got stack=%d len=%d", len(m.navStack), len(m.items))
	}
}

func TestEmptyListNavigation(t *testing.T) {
	t.Parallel()

	m := initialModel(&config.Session{}, config.Model{})
	m.height = 20
	m.allItems = make([]jellyfin.Item, 6)
	m.items = m.allItems
	m.updateKeys()

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = updated.(model)
	if m.currentItem != 4 {
		t.Fatalf("after pgdown: currentItem = %d, want 4", m.currentItem)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(model)
	if m.currentItem != 0 {
		t.Fatalf("after pgup: currentItem = %d, want 0", m.currentItem)
	}

	// Filter to zero matches, then press PageDown and GoToEnd; clearing the filter must not panic.
	m.filterActive = true
	m.filterInput.SetValue("no-match")
	m.applyFilter()
	m.updateKeys()

	for _, msg := range []tea.KeyMsg{
		{Type: tea.KeyPgDown},
		{Type: tea.KeyRunes, Runes: []rune{'G'}},
	} {
		updated, _ = m.Update(msg)
		m = updated.(model)
		if m.currentItem != 0 {
			t.Fatalf("on empty list after %q: currentItem = %d, want 0", msg.String(), m.currentItem)
		}
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(model)
	if len(m.items) != 6 || m.currentItem != 0 {
		t.Fatalf("after clearing filter: len=%d currentItem=%d, want len=6 currentItem=0", len(m.items), m.currentItem)
	}
}

func TestPageKeysDisabledWhilePlaying(t *testing.T) {
	t.Parallel()

	m := initialModel(&config.Session{}, config.Model{})
	m.height = 20
	m.allItems = make([]jellyfin.Item, 6)
	m.items = m.allItems
	m.currentItem = 2
	m.playing = &m.items[2]
	m.updateKeys()

	if m.keyMap.PageUp.Enabled() || m.keyMap.PageDown.Enabled() {
		t.Fatalf("expected PageUp and PageDown disabled while playing")
	}

	for _, msg := range []tea.KeyMsg{{Type: tea.KeyPgDown}, {Type: tea.KeyPgUp}} {
		updated, _ := m.Update(msg)
		m = updated.(model)
		if m.currentItem != 2 {
			t.Fatalf("while playing after %q: currentItem = %d, want 2", msg.String(), m.currentItem)
		}
	}
}
