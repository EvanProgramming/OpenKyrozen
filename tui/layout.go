package main

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *model) resize() {
	m.input.SetWidth(maxInt(1, m.contentWidth()-2))
	m.apiInput.SetWidth(maxInt(1, minInt(68, m.width-6)))
	m.projectInput.SetWidth(maxInt(1, minInt(68, m.width-6)))
	m.setApprovalContent()
	m.approvalView.SetHeight(maxInt(1, m.height/2-4))
	m.planScroll = minInt(m.planScroll, m.planMaxScroll())
	m.syncViewport()
}

func (m *model) setApprovalContent() {
	width := maxInt(1, m.width-4)
	m.approvalView.SetWidth(width)
	m.approvalView.SetContent(lipgloss.Wrap(m.approvalArgs, width, ""))
}

func (m model) contentWidth() int { return maxInt(1, m.width) }
func (m model) composerHeight() int {
	if m.input.LineCount() == 1 {
		return minInt(5, maxInt(1, m.input.LineInfo().Height))
	}
	wrapped := ansi.Hardwrap(ansi.Wordwrap(m.input.Value(), maxInt(1, m.input.Width()), ""), maxInt(1, m.input.Width()), true)
	return minInt(5, 1+strings.Count(wrapped, "\n"))
}
func (m model) historyHeight() int { return maxInt(1, m.height-m.chatChromeHeight()) }
func (m model) chatChromeHeight() int {
	height := 3 + m.composerHeight()
	if len(m.palette) > 0 {
		height += lipgloss.Height(m.paletteView(m.contentWidth()))
	}
	return height
}
func formatUsageTokens(value int) string {
	switch {
	case value < 1:
		return "0"
	case value < 1000:
		return fmt.Sprintf("%d", value)
	case value < 1_000_000:
		return fmt.Sprintf("%.1fK", float64(value)/1000)
	default:
		return fmt.Sprintf("%.1fM", float64(value)/1_000_000)
	}
}
func formatUsageCost(picos int) string {
	if picos <= 0 {
		return "$0.00"
	}
	dollars := float64(picos) / 1_000_000_000_000
	if dollars < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", dollars)
}
func (m model) usageSummary() string {
	tokens := m.usagePromptTokens + m.usageCompletionTokens + m.usageReasoningTokens
	if m.usageAttempts == 0 && tokens == 0 && m.usageCostPicos == 0 {
		return "No usage yet"
	}
	return fmt.Sprintf("%s tokens · %s · %d call(s)", formatUsageTokens(tokens), formatUsageCost(m.usageCostPicos), m.usageAttempts)
}
func maxInt(a, b int) int { return max(a, b) }
func minInt(a, b int) int { return min(a, b) }
func limitRows(value string, height int) string {
	if height < 1 {
		return ""
	}
	lines := strings.Split(value, "\n")
	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func clipRow(value string, width int) string {
	return ansi.Truncate(strings.ReplaceAll(value, "\n", " "), maxInt(0, width), "")
}

func ansiWrap(body string, width int) string {
	return ansi.Hardwrap(ansi.Wordwrap(body, width, ""), width, true)
}
