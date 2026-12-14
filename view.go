package main

import (
	"math"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/hacel/jfsh/internal/jellyfin"
)

var (
	blueColor       = lipgloss.Color("#000B25")
	pinkColor       = lipgloss.Color("#923FAD")
	brightPinkColor = lipgloss.Color("#B266D4")
	errColor        = lipgloss.Color("#aa0000")
	textColor       = lipgloss.AdaptiveColor{Light: "#1a1a1a", Dark: "#ddd"}
	dimTextColor    = lipgloss.AdaptiveColor{Light: "#A49FA5", Dark: "#777"}

	tabStyle        = lipgloss.NewStyle().Margin(1, 1, 1, 1).Padding(0, 2).Foreground(lipgloss.Color("#ddd")).Background(blueColor)
	currentTabStyle = tabStyle.Background(pinkColor)

	searchInputStyle = lipgloss.NewStyle().Margin(0, 0, 1, 2).Foreground(textColor)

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

	errStyle     = lipgloss.NewStyle().Foreground(errColor)
	spinnerStyle = tabStyle.UnsetBackground().Foreground(brightPinkColor)
)

func (m model) View() string {
	if m.playing != nil {
		messageView := lipgloss.NewStyle().Foreground(textColor).Render("Playing")
		title := jellyfin.GetItemTitle(*m.playing)
		titleView := lipgloss.NewStyle().Foreground(pinkColor).Render(title)
		exitView := lipgloss.NewStyle().Foreground(dimTextColor).Render("\nExit mpv to return")
		v := lipgloss.NewStyle().Padding(1, 2).BorderForeground(brightPinkColor).Render(
			lipgloss.JoinVertical(lipgloss.Top, messageView, titleView, exitView),
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, v)
	}
	if m.configOpen {
		return m.config.View()
	}

	var sections []string
	availHeight := m.height

	{
		if m.err != nil {
			v := errStyle.Render("Error: " + m.err.Error())
			v = ansi.Wordwrap(v, m.width, "")
			sections = append(sections, v)
			availHeight -= lipgloss.Height(v)
		}
	}

	{
		var tabsView string
		if len(m.navStack) == 0 {
			var tabs []string
			for i, name := range []string{ResumeTabName, NextUpTabName, RecentlyAddedTabName, SearchTabName} {
				if tab(i) == m.currentTab {
					tabs = append(tabs, currentTabStyle.Render(name))
					continue
				}
				tabs = append(tabs, tabStyle.Render(name))
			}
			tabsView = lipgloss.JoinHorizontal(lipgloss.Top, tabs...)
		} else {
			limit := 0
			if m.width > 0 {
				avail := max(m.width-6, 12)
				total := 0
				for _, frame := range m.navStack {
					total += lipgloss.Width(tabStyle.Render(frame.item.GetName()))
				}
				if total > avail {
					limit = max(avail/len(m.navStack)-6, 8)
				}
			}
			crumbs := make([]string, len(m.navStack))
			for i, frame := range m.navStack {
				name := frame.item.GetName()
				if limit > 0 {
					name = ansi.Truncate(name, limit, "…")
				}
				if i == len(m.navStack)-1 {
					crumbs[i] = currentTabStyle.Render(name)
				} else {
					crumbs[i] = tabStyle.Render(name)
				}
			}
			tabsView = lipgloss.JoinHorizontal(lipgloss.Top, crumbs...)
		}
		var spinnerView string
		if m.loading {
			spinnerView = spinnerStyle.Render(m.spinner.View())
		}
		v := lipgloss.JoinHorizontal(lipgloss.Top, tabsView, spinnerView)
		sections = append(sections, v)
		availHeight -= lipgloss.Height(v)
	}

	{
		if m.currentTab == Search && len(m.navStack) == 0 {
			v := searchInputStyle.Render(m.searchInput.View())
			sections = append(sections, v)
			availHeight -= lipgloss.Height(v)
		}
	}

	{
		if m.filterActive {
			v := searchInputStyle.Render(m.filterInput.View())
			sections = append(sections, v)
			availHeight -= lipgloss.Height(v)
		}
	}

	var helpView string
	{
		helpView = m.help.View(m.keyMap)
		helpView = lipgloss.NewStyle().Margin(0, 0, 0, 2).Render(helpView)
		availHeight -= lipgloss.Height(helpView)
	}

	{
		if len(m.items) > 0 {
			itemsPerPage := max(availHeight/3, 1)
			firstItem := max(m.currentItem-itemsPerPage/2, 0)
			if firstItem > len(m.items)-itemsPerPage {
				firstItem = max(len(m.items)-itemsPerPage, 0)
			}
			lastItem := min(firstItem+itemsPerPage, len(m.items))
			var itemViews []string
			for i := firstItem; i < lastItem; i++ {
				item := m.items[i]
				title, desc := m.itemText(item)

				// Prevent text from exceeding list width
				textwidth := m.width - 6
				title = ansi.Truncate(title, textwidth, "…")
				desc = ansi.Truncate(desc, textwidth, "…")
				if i == m.currentItem {
					title = currentTitleStyle.Render(title)
					desc = currentDescStyle.Render(desc)
				} else {
					if jellyfin.Watched(item) {
						title = titleStyle.Foreground(dimTextColor).Render(title)
					} else {
						title = titleStyle.Render(title)
					}
					desc = descStyle.Render(desc)
				}
				itemViews = append(itemViews, title, desc)
			}
			listContent := lipgloss.JoinVertical(lipgloss.Left, itemViews...)
			listContent = lipgloss.NewStyle().Width(m.width - 2).Render(listContent)

			scrollbarLines := make([]string, availHeight)
			if len(m.items) > itemsPerPage {
				thumbPosition := int(math.Round(float64(m.currentItem) / float64(len(m.items)-1) * float64(availHeight-1)))
				for i := range availHeight {
					if i == thumbPosition {
						scrollbarLines[i] = scrollbarThumbStyle.Render("█")
					} else {
						scrollbarLines[i] = scrollbarStyle.Render("│")
					}
				}
			}
			scrollbarView := lipgloss.JoinVertical(lipgloss.Left, scrollbarLines...)
			sections = append(sections, lipgloss.JoinHorizontal(lipgloss.Top, listContent, scrollbarView))
		} else {
			empty := "No items."
			if m.loading {
				empty = ""
			}
			sections = append(sections, descStyle.Height(availHeight-1).Render(empty))
		}
	}

	sections = append(sections, helpView)
	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}
