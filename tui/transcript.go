package main

import (
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// blocks are measured once per width. starts indexes each message's first
// physical row, so moving through a large conversation only visits the window.
type transcriptViewport struct {
	blocks                       [][]string
	starts                       []int
	width, height, total, offset int
	dirtyFrom                    int
	dirtyBlocks                  map[int]bool
	showDetails                  bool
}

func (v *transcriptViewport) reset() { *v = transcriptViewport{} }
func (v *transcriptViewport) invalidate(index int) {
	if len(v.dirtyBlocks) == 0 || index < v.dirtyFrom {
		v.dirtyFrom = index
	}
	if v.dirtyBlocks == nil {
		v.dirtyBlocks = make(map[int]bool)
	}
	v.dirtyBlocks[index] = true
}
func (v transcriptViewport) YOffset() int        { return v.offset }
func (v transcriptViewport) maxOffset() int      { return maxInt(0, v.total-v.height) }
func (v transcriptViewport) AtBottom() bool      { return v.offset >= v.maxOffset() }
func (v transcriptViewport) PastBottom() bool    { return v.offset > v.maxOffset() }
func (v *transcriptViewport) SetYOffset(off int) { v.offset = maxInt(0, minInt(v.maxOffset(), off)) }
func (v *transcriptViewport) GotoBottom()        { v.offset = v.maxOffset() }
func (v *transcriptViewport) ScrollUp(n int)     { v.SetYOffset(v.offset - n) }
func (v *transcriptViewport) ScrollDown(n int)   { v.SetYOffset(v.offset + n) }
func (v *transcriptViewport) PageUp()            { v.ScrollUp(v.height) }
func (v *transcriptViewport) PageDown()          { v.ScrollDown(v.height) }
func (v transcriptViewport) messageAt(row int) int {
	return sort.Search(len(v.starts), func(i int) bool { return v.starts[i] > row }) - 1
}
func (v transcriptViewport) View() string {
	i := v.messageAt(v.offset)
	if i < 0 {
		return ""
	}
	rows := make([]string, 0, v.height)
	skip := v.offset - v.starts[i]
	for ; i < len(v.blocks) && len(rows) < v.height; i++ {
		block := v.blocks[i][skip:]
		rows = append(rows, block[:minInt(len(block), v.height-len(rows))]...)
		skip = 0
	}
	return strings.Join(rows, "\n")
}

// A logical offset survives wrapping around a different terminal width.
// Ignore whitespace introduced by indentation, padding and line wrapping.
func glyphCount(row string) int {
	n := 0
	for _, r := range ansi.Strip(row) {
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

func (m *model) syncViewport() {
	if m.width < 1 || m.height < 1 {
		return
	}
	h := m.composerHeight()
	if m.input.Height() != h {
		m.input.SetHeight(h)
	}
	v := &m.view
	width := m.contentWidth()
	count := len(v.blocks)
	start := count
	rebuild := width != v.width || v.showDetails != m.showToolDetails || len(m.messages) < count
	if rebuild {
		start = 0
	}
	if len(v.dirtyBlocks) > 0 {
		start = minInt(start, v.dirtyFrom)
	}
	anchor := v.messageAt(v.offset)
	anchorRow := 0
	rewrap := width != v.width && anchor >= 0 && !m.followTail
	if anchor >= 0 {
		anchorRow = v.offset - v.starts[anchor]
	}
	glyph := 0
	if rewrap {
		for _, row := range v.blocks[anchor][:anchorRow] {
			glyph += glyphCount(row)
		}
	}
	v.height = m.historyHeight()
	if start < len(m.messages) || start < len(v.blocks) {
		// Rebuild from the earliest changed message, preserving the measured prefix.
		total := 0
		if start < len(v.starts) {
			total = v.starts[start]
		} else {
			total = v.total
		}
		if len(v.blocks) > len(m.messages) {
			v.blocks = v.blocks[:len(m.messages)]
			v.starts = v.starts[:len(m.messages)]
		}
		for i := start; i < len(m.messages); i++ {
			if i >= count {
				v.blocks = append(v.blocks, m.messageRows(i, width))
				v.starts = append(v.starts, total)
			} else {
				if rebuild || v.dirtyBlocks[i] {
					v.blocks[i] = m.messageRows(i, width)
				}
				v.starts[i] = total
			}
			total += len(v.blocks[i])
		}
		v.total = total
	}
	clear(v.dirtyBlocks)
	v.width = width
	v.showDetails = m.showToolDetails
	if m.followTail {
		v.GotoBottom()
		return
	}
	if anchor >= 0 && anchor < len(v.starts) {
		block := v.blocks[anchor]
		if rewrap {
			anchorRow = 0
			for anchorRow < len(block)-1 {
				count := glyphCount(block[anchorRow])
				if glyph < count {
					break
				}
				glyph -= count
				anchorRow++
			}
		}
		v.SetYOffset(v.starts[anchor] + minInt(anchorRow, len(block)-1))
	} else {
		v.SetYOffset(v.offset)
	}
}

func (m *model) messageRows(index, width int) []string {
	msg := &m.messages[index]
	var body string
	inner := maxInt(1, width-2)
	switch msg.role {
	case "user":
		body = brandStyle.Render("›") + " " + titleStyle.Render(msg.text)
	case "receipt":
		action := firstNonEmpty(msg.text, msg.toolAction, "Tool")
		status := strings.ToUpper(firstNonEmpty(msg.status, "success"))
		expanded := m.showToolDetails != msg.toggleDetails
		marker := "▸ Details"
		if expanded {
			marker = "▾ Details"
		}
		summary := compactText(action, maxInt(1, width-lipgloss.Width(status)-16))
		symbol := status
		if status == "SUCCESS" {
			symbol = "✓"
		}
		body = "  " + receiptStyle(msg.status).Render(symbol) + " " + softStyle.Render(summary) + "  " + mutedStyle.Render(marker)
		body = clipRow(body, width)
		if expanded && msg.toolDetail != "" {
			body += "\n" + mutedStyle.Render(msg.toolDetail)
		}
	case "thinking":
		body = amberStyle.Render("Thinking") + "  " + mutedStyle.Render(msg.text)
	default:
		if msg.streaming {
			body = softStyle.Render(msg.text) + brandStyle.Render("▌")
		} else if msg.text != "" {
			if msg.renderedWidth != inner {
				msg.rendered = renderMarkdown(msg.text, inner)
				msg.renderedWidth = inner
			}
			body = msg.rendered
		}
	}
	rows := strings.Split(ansi.Hardwrap(ansi.Wordwrap(body, width, ""), width, true), "\n")
	// Use a single line of breathing room before each human turn.
	if index > 0 && msg.role == "user" {
		rows = append([]string{""}, rows...)
	}
	return rows
}

// Expand the newest receipt inside the reader's window.
func (m *model) toggleReceipt() {
	first := maxInt(0, m.view.messageAt(m.view.offset))
	last := minInt(len(m.messages)-1, m.view.messageAt(m.view.offset+m.view.height-1))
	for i := last; i >= first; i-- {
		if m.messages[i].role == "receipt" {
			m.messages[i].toggleDetails = !m.messages[i].toggleDetails
			m.view.invalidate(i)
			return
		}
	}
}

func (m *model) toggleReceiptAt(y int) bool {
	if y < 1 || y > m.view.height {
		return false
	}
	row := m.view.offset + y - 1
	if row >= m.view.total {
		return false
	}
	index := m.view.messageAt(row)
	if index < 0 || index >= len(m.messages) || m.messages[index].role != "receipt" || m.view.starts[index] != row {
		return false
	}
	m.messages[index].toggleDetails = !m.messages[index].toggleDetails
	m.view.invalidate(index)
	return true
}

func receiptSummary(receipt map[string]any) string {
	action := firstNonEmpty(stringValue(receipt, "action"), "Tool")
	if receiptStatus(receipt) != "success" {
		return action
	}
	var verb string
	switch action {
	case "write_file":
		verb = "Wrote"
	case "read_file":
		verb = "Read"
	case "edit_file":
		verb = "Edited"
	case "list_dir":
		verb = "Listed"
	case "run_cmd", "run_command", "execute_terminal_command":
		return "Ran command"
	default:
		return action
	}
	args, _ := receipt["args"].(map[string]any)
	path := stringValue(args, "path")
	if path == "" {
		return action
	}
	return verb + " " + filepath.Base(path)
}
