package main

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const screenUtility screen = "utility"

type conversationKey struct {
	scope, session string
}

type conversationInput struct {
	draft  string
	queue  []string
	paused bool
}

type workspaceUI struct {
	pickerFilter    string
	pickerSearching bool
	modelChoices    []string
	recoveryScreen  screen

	conversations      map[conversationKey]*conversationInput
	navigationRequest  string
	activeTurn         string
	utility            string
	filter             string
	selected           int
	instructionText    string
	instructionRequest string
	editing            bool
	editor             textarea.Model
	motionScheduled    bool
}

func (m *model) conversation() *conversationInput {
	if m.conversations == nil {
		m.conversations = make(map[conversationKey]*conversationInput)
	}
	id := conversationKey{m.activeScopeID, m.activeSessionID}
	if m.conversations[id] == nil {
		m.conversations[id] = &conversationInput{}
	}
	return m.conversations[id]
}

func (m *model) selectConversation(scope, id string) {
	if id == "" || (scope == m.activeScopeID && id == m.activeSessionID) {
		return
	}
	if m.activeSessionID == "" || (m.activeScopeID == "" && id == m.activeSessionID) {
		state := m.conversation()
		delete(m.conversations, conversationKey{m.activeScopeID, m.activeSessionID})
		m.activeScopeID, m.activeSessionID = scope, id
		m.conversations[conversationKey{scope, id}] = state
		state.draft = m.input.Value()
		return
	}
	m.conversation().draft = m.input.Value()
	m.activeScopeID, m.activeSessionID = scope, id
	m.input.SetValue(m.conversation().draft)
	m.refreshPalette()
	m.followTail = true
}

func (m model) queueHint() string {
	state := m.conversations[conversationKey{m.activeScopeID, m.activeSessionID}]
	if state == nil || len(state.queue) == 0 {
		return ""
	}
	label := "queued"
	if state.paused {
		label = "paused"
	}
	return fmt.Sprintf("%d %s · /queue", len(state.queue), label)
}

func (m *model) dispatchNext() {
	state := m.conversation()
	if m.navigationRequest != "" || state.paused || len(state.queue) == 0 || m.busy || m.activeTurn != "" || m.screen != screenChat || m.navigationFocused || m.pendingQuestion != nil || m.pendingPlan != nil || !m.backendReady {
		return
	}
	text := state.queue[0]
	state.queue = state.queue[1:]
	m.startTurn(text)
}

func (m *model) startTurn(text string) {
	m.activeTurn = fmt.Sprintf("tui-%d", m.requestCount+1)
	m.send("submit", map[string]any{"text": text})
	if m.screen == screenError {
		m.activeTurn = ""
		state := m.conversation()
		state.queue = append([]string{text}, state.queue...)
		state.paused = true
		return
	}
	m.messages = append(m.messages, chatMessage{role: "user", text: text}, chatMessage{role: "assistant", streaming: true})
	m.busy, m.followTail = true, true
	m.status = "Working…"
	m.thinkingText = ""
}

func (m *model) openUtility(name string) {
	m.utility, m.screen, m.filter, m.selected, m.editing = name, screenUtility, "", 0, false
	if name == "instructions" {
		m.instructionText = ""
		m.instructionRequest = fmt.Sprintf("tui-%d", m.requestCount+1)
		m.send("command", map[string]any{"name": "instructions"})
	}
}

func (m model) actionMatches() []command {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	items := []command{}
	var descriptions []command
	for _, c := range commands {
		if strings.HasPrefix(c.name, q) {
			items = append(items, c)
			continue
		}
		if strings.Contains(strings.ToLower(c.name+" "+strings.Join(c.aliases, " ")+" "+c.description), q) {
			descriptions = append(descriptions, c)
		}
	}
	return append(items, descriptions...)
}

func (m *model) runAction(name string) {
	m.pickerSearching = false
	m.pickerFilter = ""
	switch name {
	case "help", "instructions", "queue", "tasks", "usage", "commands":
		m.openUtility(name)
	case "settings":
		m.screen = screenSettings
		m.settingsIdx = 0
	case "permissions", "permission":
		if m.activeTurn != "" || m.busy {
			m.status = "Change permissions after this turn finishes."
			return
		}
		m.openPermissions(m.permissionMode)
	case "latest":
		m.followTail = true
		m.view.GotoBottom()
	default:
		words := strings.Fields(strings.ToLower(name))
		if len(words) > 0 {
			switch words[0] {
			case "cancel":
				m.conversation().paused = true
			case "update":
				if m.activeTurn != "" || m.busy {
					m.status = "Wait for the current turn before updating."
					return
				}
			}
		}
		m.send("command", map[string]any{"name": "/" + name})
	}
}

func (m *model) openPermissions(mode string) {
	m.screen = screenPermissions
	m.permissionIdx = 0
	for i, s := range []string{"ask", "full_jev", "full"} {
		if s == mode {
			m.permissionIdx = i
		}
	}
}

// Keep input routing and the shortcut reference in the same table.
var chatActions = map[string]string{"ctrl+p": "commands", "f1": "help", "ctrl+r": "details"}

func (m model) utilityRows() []string {
	rows := []string{}
	switch m.utility {
	case "commands", "help":
		if m.utility == "help" {
			for _, key := range []string{"ctrl+p", "ctrl+r", "f1"} {
				rows = append(rows, key+"   "+chatActions[key])
			}
			rows = append(rows, "Ctrl+B   Projects and chats", "Enter   Send or queue", "Ctrl+J   New line", "PgUp / PgDn   Read conversation", "")
		}
		for _, c := range m.actionMatches() {
			rows = append(rows, "/"+c.name+"   "+c.description)
		}
	case "instructions":
		content := m.instructionText
		if content == "" {
			content = "Reading workspace instructions…"
		}
		return strings.Split(lipgloss.Wrap(ansi.Strip(content), maxInt(1, m.width-6), ""), "\n")
	case "tasks":
		return m.taskDetailLines()
	case "usage":
		return []string{m.usageSummary(), fmt.Sprintf("%d provider attempts · %s", m.usageAttempts, m.usageScope)}
	case "queue":
		if state := m.conversations[conversationKey{m.activeScopeID, m.activeSessionID}]; state != nil {
			for i, v := range state.queue {
				rows = append(rows, fmt.Sprintf("%d   %s", i+1, strings.Join(strings.Fields(v), " ")))
			}
		}
	}
	return rows
}

func (m model) utilityView() string {
	title := map[string]string{"commands": "Commands", "help": "Keyboard and commands", "instructions": "Workspace instructions", "tasks": "Tasks", "queue": "Queued follow-ups", "usage": "Session usage", "answer": "Your answer", "revision": "Revise the plan"}[m.utility]
	width := maxInt(1, m.width-4)
	lines := []string{titleStyle.Render(title), ""}
	hint := "PgUp/PgDn scroll · Esc back"
	if m.editing {
		lines = append(lines, m.editor.View())
		hint = "Enter save · Ctrl+J new line · Esc discard"
	} else {
		rows := m.utilityRows()
		picker := m.utility == "commands" || m.utility == "queue"
		if m.utility == "commands" {
			lines = append(lines, "Search › "+m.filter)
			hint = "Type to filter · Enter choose · Esc back"
		}
		if m.utility == "queue" {
			hint = "Enter edit · D withdraw · R resume · Esc back"
		}
		height := maxInt(1, m.height-len(lines)-2)
		start := minInt(m.selected, maxInt(0, len(rows)-height))
		if picker {
			start = maxInt(0, m.selected-height+1)
		}
		if len(rows) == 0 {
			lines = append(lines, mutedStyle.Render("No items"))
		}
		for i := start; i < minInt(len(rows), start+height); i++ {
			s := compactText(rows[i], width-2)
			if m.utility == "instructions" {
				s = rows[i]
			}
			if i == m.selected && picker {
				s = brandStyle.Render("› " + s)
			} else {
				s = "  " + s
			}
			lines = append(lines, s)
		}
	}
	lines = append(lines, "", mutedStyle.Render(compactText(hint, width)))
	return limitRows(strings.Join(lines, "\n"), m.height)
}

func (m *model) utilityKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	state := m.conversation()
	if m.editing {
		switch key {
		case "esc":
			m.editing = false
			if m.utility == "answer" {
				m.screen = screenQuestion
			} else if m.utility == "revision" {
				m.screen = screenPlan
			}
		case "ctrl+j":
			m.editor.InsertString("\n")
		case "enter":
			if s := strings.TrimSpace(m.editor.Value()); s != "" && m.utility == "answer" {
				m.editing = false
				return m.answerQuestion(s)
			}
			if s := strings.TrimSpace(m.editor.Value()); s != "" && m.utility == "revision" {
				m.editing = false
				m.screen = screenChat
				m.startTurn(s)
				return nil
			}
			if s := strings.TrimSpace(m.editor.Value()); s != "" && m.selected < len(state.queue) {
				state.queue[m.selected] = s
				m.editing = false
			}
		default:
			var cmd tea.Cmd
			m.editor, cmd = m.editor.Update(msg)
			return cmd
		}
		return nil
	}
	rows := m.utilityRows()
	last := maxInt(0, len(rows)-1)
	switch key {
	case "esc":
		m.screen = screenChat
		return m.input.Focus()
	case "up":
		m.selected = maxInt(0, m.selected-1)
	case "down":
		m.selected = minInt(last, m.selected+1)
	case "pgup":
		m.selected = maxInt(0, m.selected-maxInt(1, m.height-5))
	case "pgdown":
		m.selected = minInt(last, m.selected+maxInt(1, m.height-5))
	case "home":
		m.selected = 0
	case "end":
		m.selected = last
	case "enter":
		if m.utility == "commands" && len(rows) > 0 {
			name := m.actionMatches()[m.selected].name
			m.screen = screenChat
			if name == "quit" {
				return tea.Quit
			}
			m.runAction(name)
		} else if m.utility == "queue" && m.selected < len(state.queue) {
			return m.startEditor(state.queue[m.selected])
		}
	default:
		switch m.utility {
		case "commands":
			m.filter = editFilter(m.filter, msg)
			m.selected = 0
		case "queue":
			if key == "d" && m.selected < len(state.queue) {
				state.queue = append(state.queue[:m.selected], state.queue[m.selected+1:]...)
				m.selected = minInt(m.selected, maxInt(0, len(state.queue)-1))
			}
			if key == "r" {
				state.paused = false
				m.screen = screenChat
			}
		}
	}
	return nil
}

func editFilter(current string, msg tea.KeyPressMsg) string {
	if msg.String() == "backspace" {
		r := []rune(current)
		if len(r) > 0 {
			return string(r[:len(r)-1])
		}
		return ""
	}
	return current + msg.Text
}

var settingLabels = []string{"Show tool details", "Interaction mode", "System One backend", "Decision Assist", "Kev private context", "Main model"}

func filterIndices(items []string, query string) []int {
	var result []int
	for i, item := range items {
		if strings.Contains(strings.ToLower(item), strings.ToLower(query)) {
			result = append(result, i)
		}
	}
	return result
}
func (m model) providerIndices() []int { return filterIndices(m.providerList, m.pickerFilter) }
func (m model) settingIndices() []int  { return filterIndices(settingLabels, m.pickerFilter) }
func (m *model) filterPicker(msg tea.KeyPressMsg) bool {
	if m.screen != screenSettings && m.screen != screenProvider {
		return false
	}
	key := msg.String()
	if key == "ctrl+f" {
		m.pickerSearching = true
		return true
	}
	if !m.pickerSearching {
		return false
	}
	pick := &m.providerIdx
	indices := m.providerIndices
	if m.screen == screenSettings {
		pick = &m.settingsIdx
		indices = m.settingIndices
	}
	switch key {
	case "esc":
		m.pickerFilter = ""
		m.pickerSearching = false
	case "up", "down":
		items := indices()
		for i, n := range items {
			if n == *pick {
				direction := 1
				if key == "up" {
					direction = -1
				}
				*pick = items[(i+direction+len(items))%len(items)]
				break
			}
		}
	case "enter":
		return len(indices()) == 0
	default:
		m.pickerFilter = editFilter(m.pickerFilter, msg)
		if items := indices(); len(items) > 0 {
			*pick = items[0]
		}
	}
	return true
}

func (m *model) startEditor(value string) tea.Cmd {
	m.editor = textarea.New()
	m.editor.ShowLineNumbers = false
	m.editor.CharLimit = 12000
	m.editor.SetWidth(maxInt(1, m.width-6))
	m.editor.SetHeight(minInt(5, maxInt(1, m.height-5)))
	m.editor.SetValue(value)
	m.editing = true
	return m.editor.Focus()
}
