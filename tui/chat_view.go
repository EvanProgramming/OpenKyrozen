package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
)

func (m model) chatView() string {
	width := m.contentWidth()
	blocks := []string{m.chatHeader()}
	history := m.view.View()
	blocks = append(blocks, fitBody(history, m.historyHeight()))
	if len(m.palette) > 0 {
		blocks = append(blocks, m.paletteView(width))
	}
	blocks = append(blocks, m.chatStatus(width), m.composer(width), m.chatFooter(width))
	content := strings.Join(blocks, "\n")
	if m.navigationOpen && m.screen == screenChat {
		return m.bottomSheet(content, m.navigationSidebar(width, maxInt(3, m.height*2/3)))
	}
	return content
}

func fitBody(content string, height int) string {
	lines := strings.Split(content, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n") + strings.Repeat("\n", maxInt(0, height-len(lines)))
}

// Fit one row by dropping the lowest-priority fields before truncating either edge.
func edgeRow(left, right string, width int) string {
	if right == "" {
		return clipRow(left, width)
	}
	spare := width - lipgloss.Width(right) - 2
	if spare < 4 {
		return clipRow(right, width)
	}
	left = clipRow(left, spare)
	return left + strings.Repeat(" ", maxInt(2, width-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

func (m model) chatHeader() string {
	width := m.contentWidth()
	workspace := filepath.Base(firstNonEmpty(m.workspace, m.project, "Global"))
	context := workspace
	for _, group := range m.navigation {
		if group.scopeID != m.activeScopeID {
			continue
		}
		context = firstNonEmpty(group.name, workspace)
		for _, chat := range group.chats {
			if chat.id == m.activeSessionID {
				context += " / " + firstNonEmpty(chat.title, "New chat")
				break
			}
		}
		break
	}
	left := brandStyle.Render("OpenKyrozen") + "   " + mutedStyle.Render(context)
	right := ""
	if m.availableVersion != "" {
		right = amberStyle.Render("Update available · /update")
	}
	return contextStyle.Copy().Render(edgeRow(left, right, width))
}

func (m model) chatStatus(width int) string {
	status := m.thinkingText
	if m.busy {
		status = taskSpinner(m.motionFrame) + " " + firstNonEmpty(status, m.status, "Working…")
	}
	if m.permissionStatus == "checking" {
		status = "Jev checking…"
	} else if m.permissionStatus == "approval_required" {
		status = "Approval required"
	}
	if hint := m.queueHint(); hint != "" {
		status = strings.TrimSpace(hint + "  " + status)
	}
	if !m.followTail {
		status = strings.TrimSpace("↓ Latest · End   " + status)
	}
	if status == "" && m.status != "" && !strings.EqualFold(m.status, "ready") {
		status = m.status
	}
	if status == "" {
		return rule(width)
	}
	status = compactText(status, maxInt(1, width-4))
	return mutedStyle.Render("  "+status+" ") + rule(maxInt(1, width-lipgloss.Width(status)-3))
}

func (m model) chatFooter(width int) string {
	mode := firstNonEmpty(m.interactionMode, "auto")
	if m.effectiveMode != "" && mode != m.effectiveMode {
		mode += " → " + m.effectiveMode
	}
	access := map[string]string{"ask": "Ask before tools", "full_jev": "Full access + Jev", "full": "Full access"}[m.permissionMode]
	left := brandStyle.Render(mode) + " · " + mutedStyle.Render(access)
	hints := "Enter send"
	if m.busy {
		hints = "Enter queue"
	}
	if width >= 50 {
		hints += "   / Commands"
	}
	modelName := m.modelName
	if m.mainModel != "" && m.mainModel != "auto" {
		modelName = m.mainModel
	}
	if modelName != "" {
		left += " · " + mutedStyle.Render(compactText(modelName, maxInt(8, width/3)))
	}
	return edgeRow(left, mutedStyle.Render(hints), width)
}

func (m model) composer(width int) string {
	return composerStyle.Copy().Width(width).MaxWidth(width).Render(m.input.View())
}

func (m model) paletteView(width int) string {
	if len(m.palette) == 0 {
		return ""
	}
	if width < 12 {
		return titleStyle.Render(compactText("Commands", width))
	}
	rowWidth := maxInt(1, width-6)
	visible := maxInt(1, minInt(len(m.palette), 5))
	start := 0
	if m.paletteIndex >= visible {
		start = m.paletteIndex - visible + 1
	}
	end := minInt(len(m.palette), start+visible)
	title := fmt.Sprintf("Commands %d–%d of %d", start+1, end, len(m.palette))
	if len(m.palette) > visible {
		title += " · ↑↓ more"
	}
	lines := []string{sectionStyle.Render(title)}
	for index := start; index < end; index++ {
		item := m.palette[index]
		cursor := mutedStyle.Render("·")
		rowStyle := lipgloss.NewStyle().Width(rowWidth).Padding(0, 1)
		if index == m.paletteIndex {
			cursor = brandStyle.Render("›")
			rowStyle = rowStyle.Background(lipgloss.Color(surfaceHi))
			if m.transitionTick > 0 && m.motionFrame%2 == 0 {
				cursor = brandStyle.Render("»")
			}
		}
		descriptionWidth := maxInt(1, rowWidth-len(item.name)-5)
		row := cursor + " " + titleStyle.Render("/"+item.name) + "  " + mutedStyle.Render(compactText(item.description, descriptionWidth))
		lines = append(lines, rowStyle.MaxWidth(rowWidth).Render(row))
	}
	panelWidth := maxInt(1, width-4)
	return paletteStyle.Copy().Width(panelWidth).MaxWidth(panelWidth).Render(strings.Join(lines, "\n"))
}

func (m model) overPalette(y int) bool {
	if len(m.palette) == 0 {
		return false
	}
	start := 1 + m.historyHeight()
	return y >= start && y < start+lipgloss.Height(m.paletteView(m.contentWidth()))
}
func (m model) overLatest(x, y int) bool {
	return !m.navigationOpen && !m.followTail && x >= 2 && x < 2+lipgloss.Width("↓ Latest · End") && y == m.height-m.composerHeight()-2
}
func (m model) sheetStartRow() int {
	var sheet string
	switch {
	case m.navigationOpen && m.screen == screenChat:
		sheet = m.navigationSidebar(m.contentWidth(), maxInt(3, m.height*2/3))
	case m.screen == screenPlan:
		sheet = m.planModal(maxInt(1, m.width-6))
	case m.screen == screenApproval:
		sheet = m.approvalBody()
	default:
		return m.height
	}
	return m.sheetTop(sheet)
}
