package main

import (
	tea "charm.land/bubbletea/v2"
	"strings"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
	case backendStartedMsg:
		if msg.err != nil {
			m.setError("Could not start the Python backend: " + msg.err.Error())
		} else {
			payload := map[string]any{"project": m.project, "global": m.global}
			if m.onboardingKind != "" {
				payload["onboarding"] = m.onboardingKind
				payload["onboarding_previous_version"] = m.onboardingPreviousVersion
			}
			m.send("start", payload)
			cmds = append(cmds, waitBackend(m.bridge))
		}
	case backendEventsMsg:
		for _, line := range msg.lines {
			m.reduceBackendLine(line)
			if m.restart {
				m.bridge.stop()
				return m, tea.Quit
			}
		}
		cmds = append(cmds, waitBackend(m.bridge))
		m.maybeMotion(&cmds)
	case backendLineMsg:
		m.reduceBackendLine(msg)
		if m.restart {
			m.bridge.stop()
			return m, tea.Quit
		}
		cmds = append(cmds, waitBackend(m.bridge))
		m.maybeMotion(&cmds)
	case tea.MouseWheelMsg:
		// Capture wheel input while the TUI is active. Without mouse reporting,
		// Warp and native terminals scroll their own screen instead of this
		// viewport, which makes the full-screen app appear to disappear.
		if msg.Button != tea.MouseWheelUp && msg.Button != tea.MouseWheelDown {
			break
		}
		step := 1
		if msg.Button == tea.MouseWheelUp {
			step = -1
		}
		if m.screen == screenUtility && m.editing {
			break
		}
		if m.screen == screenUtility {
			m.selected = minInt(maxInt(0, len(m.utilityRows())-1), maxInt(0, m.selected+step*3))
		} else if m.screen == screenChat && m.navigationFocused && msg.Y >= m.sheetStartRow() {
			m.navigationIndex = minInt(maxInt(0, len(m.navigationTargets())-1), maxInt(0, m.navigationIndex+step))
		} else if m.screen == screenChat && len(m.palette) > 0 && m.overPalette(msg.Y) {
			m.paletteIndex = minInt(len(m.palette)-1, maxInt(0, m.paletteIndex+step))
		} else if m.screen == screenProvider || m.screen == screenSettings || m.screen == screenPermissions || m.screen == screenMode || m.screen == screenQuestion || m.screen == screenSelfLearning {
			key := tea.KeyDown
			if step < 0 {
				key = tea.KeyUp
			}
			m.handleKey(tea.KeyPressMsg{Code: key})
		} else if m.screen == screenAgents {
			m.agentScroll = maxInt(0, m.agentScroll+3*step)
		} else if m.screen == screenGraph {
			if msg.Button == tea.MouseWheelUp {
				m.graphZoom = minInt(5, m.graphZoom+1)
			} else {
				m.graphZoom = maxInt(-1, m.graphZoom-1)
			}
		} else if m.screen == screenPlan && msg.Y >= m.sheetStartRow() {
			if msg.Button == tea.MouseWheelUp {
				m.scrollPlan(-3)
			} else {
				m.scrollPlan(3)
			}
		} else if m.screen == screenApproval && msg.Y >= m.sheetStartRow() {
			if msg.Button == tea.MouseWheelUp {
				m.approvalView.ScrollUp(mouseWheelScrollStep)
			} else {
				m.approvalView.ScrollDown(mouseWheelScrollStep)
			}
		} else if m.screen == screenChat || m.screen == screenApproval || m.screen == screenPlan {
			switch msg.Button {
			case tea.MouseWheelUp:
				m.view.ScrollUp(mouseWheelScrollStep)
			case tea.MouseWheelDown:
				m.view.ScrollDown(mouseWheelScrollStep)
			default:
			}
			m.followTail = m.view.AtBottom()
		}
	case tea.MouseClickMsg:
		if m.screen == screenChat && msg.Button == tea.MouseLeft && m.overLatest(msg.X, msg.Y) {
			m.followTail = true
			m.view.GotoBottom()
		} else if m.screen == screenChat && !m.navigationOpen && msg.Button == tea.MouseLeft {
			m.toggleReceiptAt(msg.Y)
		} else if m.screen == screenGraph && msg.Button == tea.MouseLeft {
			nodes := m.visibleGraphNodes()
			firstNodeRow := m.graphNodeStartRow()
			index := msg.Y - firstNodeRow
			if index >= 0 && index < len(nodes) {
				m.graphSelected = index
			}
		}
	case githubAuthDoneMsg:
		m.screen = screenChat
		if msg.err != nil {
			m.messages = append(m.messages, chatMessage{role: "assistant", text: "GitHub authentication was not completed: " + msg.err.Error()})
		}
		m.send("command", map[string]any{"name": "/github status"})
	case backendExitMsg:
		if m.screen != screenError {
			m.setError("Backend stopped. Restart Kyrozen to reconnect.")
		}
		if m.activeTurn != "" {
			m.finishInterruptedReply("Backend disconnected.")
		}
		m.conversation().paused = true
		m.backendReady = false
		m.activeTurn = ""
		m.navigationRequest = ""
	case tickMsg:
		m.motionScheduled = false
		m.motionFrame++
		if m.taskFlashTick > 0 {
			m.taskFlashTick--
			if m.taskFlashTick == 0 {
				m.taskFlashID = ""
			}
		}
		if m.transitionTick > 0 {
			m.transitionTick--
		}
		m.maybeMotion(&cmds)
	case tea.KeyPressMsg:
		cmd, quit := m.handleKey(msg)
		if quit {
			m.bridge.stop()
			return m, tea.Quit
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	case tea.PasteMsg:
		if m.updateInProgress {
			break
		}
		var cmd tea.Cmd
		switch m.screen {
		case screenAPIKey:
			m.apiInput, cmd = m.apiInput.Update(msg)
		case screenModel, screenCustomProvider:
			m.apiInput, cmd = m.apiInput.Update(msg)
		case screenGraph:
			if m.graphSearching {
				m.graphInput, cmd = m.graphInput.Update(msg)
			}
		case screenProject:
			m.projectInput, cmd = m.projectInput.Update(msg)
		case screenUtility:
			if m.editing {
				m.editor, cmd = m.editor.Update(msg)
			} else if m.utility == "commands" {
				m.filter += msg.Content
				m.selected = 0
			}
		case screenChat:
			if m.navigationFocused {
				if m.navigationSearching {
					m.navigationFilter += msg.Content
					m.navigationIndex = 0
				}
				break
			}
			m.input, cmd = m.input.Update(msg)
			m.refreshPalette()
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	m.dispatchNext()
	m.syncViewport()
	return m, tea.Batch(cmds...)
}

func (m model) animating() bool {
	return !m.reducedMotion && (m.updateInProgress || m.busy || m.hasRunningTask() || m.taskFlashTick > 0 || m.transitionTick > 0)
}

func (m *model) maybeMotion(cmds *[]tea.Cmd) {
	if m.animating() && !m.motionScheduled {
		m.motionScheduled = true
		*cmds = append(*cmds, motionTick())
	}
}

func (m model) hasRunningTask() bool {
	for _, task := range m.tasks {
		if strings.EqualFold(task.status, "running") || strings.EqualFold(task.status, "active") || strings.EqualFold(task.status, "in_progress") {
			return true
		}
	}
	return false
}
