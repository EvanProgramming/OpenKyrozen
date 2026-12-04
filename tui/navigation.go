package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

type navigationTarget struct{ scopeID, id, path, kind, label string }

func (m model) navigationTargets() []navigationTarget {
	filter := strings.ToLower(strings.TrimSpace(m.navigationFilter))
	var rows []navigationTarget
	for _, group := range m.navigation {
		matches := strings.Contains(strings.ToLower(group.name), filter)
		var children []navigationTarget
		for _, chat := range group.chats {
			label := firstNonEmpty(chat.title, "New chat")
			if matches || strings.Contains(strings.ToLower(label), filter) {
				children = append(children, navigationTarget{scopeID: group.scopeID, id: chat.id, path: group.path, kind: "chat", label: label})
			}
		}
		if matches || len(children) > 0 {
			kind := "workspace"
			if group.scope == "project" {
				kind = "project"
			}
			rows = append(rows, navigationTarget{scopeID: group.scopeID, path: group.path, kind: kind, label: group.name})
			rows = append(rows, children...)
		}
	}
	return rows
}

func (m model) navigationSidebar(width, height int) string {
	lines := []string{brandStyle.Render("Sessions")}
	if m.navigationSearching || m.navigationFilter != "" {
		lines = append(lines, titleStyle.Render("Search  "+m.navigationFilter+"▏"))
	}
	rows := m.navigationTargets()
	available := maxInt(1, height-len(lines)-2)
	selected := maxInt(0, minInt(len(rows)-1, m.navigationIndex))
	start := maxInt(0, selected-available+1)
	for i := start; i < minInt(start+available, len(rows)); i++ {
		row := rows[i]
		prefix, style := "  ", titleStyle
		if row.kind == "chat" {
			prefix, style = "    ", softStyle
		}
		marker := "  "
		if i == selected {
			marker, style = "› ", brandStyle
		}
		label := row.label
		if row.kind == "chat" && row.id == m.activeSessionID {
			label += "  · current"
		}
		lines = append(lines, style.Render(clipRow(marker+prefix+label, width-2)))
	}
	if len(rows) == 0 {
		lines = append(lines, mutedStyle.Render("No matching sessions"))
	}
	lines = append(lines, "", mutedStyle.Render(clipRow("Enter open   Ctrl+F search   N new chat   P new project   D delete   Esc close", width-2)))
	return strings.Join(lines, "\n")
}

func (m model) taskDetailLines() []string {
	list := m.tasks
	lines := []string{}
	if plan := m.workingPlan; plan != nil {
		list = plan.tasks
		lines = append(lines, titleStyle.Render(fmt.Sprintf("Working plan · v%d · %s", plan.revision, plan.status)))
		if plan.reason != "" {
			lines = append(lines, softStyle.Render(plan.reason))
		}
	}
	names := map[string]string{}
	for _, task := range list {
		names[task.id] = task.description
	}
	for _, task := range list {
		icon, style, label := taskState(task.status, m.motionFrame)
		if task.status == "succeeded" {
			label = "verified"
		}
		if len(task.supersededBy) > 0 && task.status == "cancelled" {
			label = "superseded"
		}
		lines = append(lines, style.Render(icon+" "+label)+"  "+softStyle.Render(task.description))
		if task.reason != "" {
			lines = append(lines, mutedStyle.Render("  "+task.reason))
		}
		if len(task.supersededBy) > 0 {
			replaced := []string{}
			for _, id := range task.supersededBy {
				replaced = append(replaced, firstNonEmpty(names[id], id))
			}
			lines = append(lines, mutedStyle.Render("  Replaced by "+strings.Join(replaced, ", ")))
		}
	}
	if len(lines) == 0 {
		lines = append(lines, "No active tasks")
	}
	return lines
}

// A decision sheet occupies the lower part of the current conversation. Its
// final action row stays visible even when terminal space is constrained.
func (m model) bottomSheet(background, body string) string {
	width, height := maxInt(1, m.width), maxInt(1, m.height)
	style := lipgloss.NewStyle().Background(lipgloss.Color(surface)).Width(width).MaxWidth(width).Padding(0, 1)
	lines := strings.Split(ansiWrap(body, maxInt(1, width-2)), "\n")
	room := maxInt(1, height-2)
	if len(lines) > room {
		lines = append(lines[:maxInt(0, room-1)], lines[len(lines)-1])
	}
	sheet := rule(width) + "\n" + style.Render(strings.Join(lines, "\n"))
	remaining := height - lipgloss.Height(sheet)
	if remaining <= 0 {
		return limitRows(sheet, height)
	}
	if m.followTail && len(m.messages) > 0 && remaining > 1 {
		v := m.view
		v.height = remaining - 1
		v.GotoBottom()
		return m.chatHeader() + "\n" + fitBody(v.View(), v.height) + "\n" + sheet
	}
	return fitBody(background, remaining) + "\n" + sheet
}

func (m model) sheetTop(body string) int {
	rows := strings.Count(ansiWrap(body, maxInt(1, m.width-2)), "\n") + 1
	return maxInt(0, m.height-1-minInt(rows, maxInt(1, m.height-2)))
}
