package main

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
)

func rule(width int) string { return ruleStyle.Render(strings.Repeat("─", maxInt(1, width))) }

func taskSpinner(frame int) string {
	return []string{"◐", "◓", "◑", "◒"}[maxInt(0, frame)%4]
}

func taskState(status string, frame int) (string, lipgloss.Style, string) {
	switch strings.ToLower(status) {
	case "succeeded", "completed", "complete", "done":
		return "✓", greenStyle, "completed"
	case "running", "active", "in_progress":
		return taskSpinner(frame), amberStyle, "running"
	case "failed":
		return "×", redStyle, "failed"
	case "blocked":
		return "⊘", redStyle, "blocked"
	default:
		return "○", mutedStyle, firstNonEmpty(status, "pending")
	}
}

func receiptStyle(status string) lipgloss.Style {
	switch strings.ToLower(status) {
	case "blocked", "approval_denied":
		return amberStyle
	case "failure", "failed", "error":
		return redStyle
	default:
		return greenStyle
	}
}

func compactText(value string, width int) string {
	return ansi.Truncate(strings.TrimSpace(strings.ReplaceAll(value, "\n", " ")), maxInt(0, width), "…")
}
