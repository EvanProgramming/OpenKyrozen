package main

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func (m model) View() tea.View {
	var content string
	if m.screen == screenUtility {
		content = m.utilityView()
	} else if m.screen == screenGraph {
		content = m.graphExplorer()
	} else if m.screen == screenAgents {
		content = m.agentExplorer()
	} else if m.screen == screenUpdating {
		content = m.updatingView()
	} else {
		content = m.chatView()
		if m.screen != screenChat {
			content = m.modal(content)
		}
	}
	view := tea.NewView(fillBackground(content, m.width, m.height))
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.BackgroundColor = lipgloss.Color(ink)
	view.ForegroundColor = lipgloss.Color(white)
	view.WindowTitle = "OpenKyrozen"
	return view
}

func (m model) updatingView() string {
	lines := []string{brandStyle.Render("OpenKyrozen"), "", titleStyle.Render("Updating OpenKyrozen"), amberStyle.Render(taskSpinner(m.motionFrame) + " " + firstNonEmpty(m.status, "Preparing the update…")), "", softStyle.Render("OpenKyrozen will restart when the update finishes.")}
	return detailPage(lines, "Ctrl+C emergency quit", m.width, m.height)
}
