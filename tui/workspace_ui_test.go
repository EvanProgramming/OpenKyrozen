package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func queueModel(t *testing.T) (model, *bytes.Buffer) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("KYROZEN_REDUCED_MOTION", "1")
	m := initialModel("", true)
	m.screen, m.backendReady, m.activeSessionID = screenChat, true, "first"
	m.width, m.height = 120, 30
	m.resize()
	out := new(bytes.Buffer)
	m.bridge.stdin = bufio.NewWriter(out)
	return m, out
}

func TestQueuedTurnsWaitForMatchingIdleAndRetainDraft(t *testing.T) {
	m, out := queueModel(t)
	m.startTurn("first")
	id := m.activeTurn
	m.input.SetValue("next")
	m.submit()
	m.input.SetValue("unfinished")
	m.handleBackendEvent(backendEvent{"event": "response", "request_id": id, "text": "done"})
	m.handleBackendEvent(backendEvent{"event": "status", "request_id": "other", "state": "ready", "busy": false})
	m.dispatchNext()
	if strings.Count(out.String(), `"command":"submit"`) != 1 {
		t.Fatal("sent during active turn")
	}
	m.handleBackendEvent(backendEvent{"event": "status", "request_id": id, "state": "ready", "busy": false})
	m.dispatchNext()
	m.dispatchNext()
	if strings.Count(out.String(), `"command":"submit"`) != 2 || !strings.Contains(out.String(), `"text":"next"`) || m.input.Value() != "unfinished" {
		t.Fatal(out.String(), m.input.Value())
	}
}

func TestQueueEditWithdrawPauseAndChatSwitch(t *testing.T) {
	m, out := queueModel(t)
	s := m.conversation()
	s.queue = []string{"one", "two"}
	s.paused = true
	m.input.SetValue("first draft")
	m.openUtility("queue")
	m.utilityKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.editor.SetValue("edited")
	m.utilityKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if s.queue[0] != "edited" {
		t.Fatal(s.queue)
	}
	m.utilityKey(tea.KeyPressMsg{Code: 'd', Text: "d"})
	m.utilityKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.selectConversation("global", "second")
	m.input.SetValue("second draft")
	m.dispatchNext()
	m.selectConversation("", "first")
	m.dispatchNext()
	if out.Len() != 0 || m.input.Value() != "first draft" || len(s.queue) != 1 || s.queue[0] != "two" {
		t.Fatal(out.String(), s)
	}
	m.openUtility("queue")
	m.utilityKey(tea.KeyPressMsg{Code: 'r', Text: "r"})
	m.dispatchNext()
	if !strings.Contains(out.String(), `"text":"two"`) {
		t.Fatal(out.String())
	}
}

func TestToolDecisionAndErrorPauseDispatch(t *testing.T) {
	m, out := queueModel(t)
	m.startTurn("query")
	id := m.activeTurn
	m.conversation().queue = []string{"next"}
	m.handleBackendEvent(backendEvent{"event": "error", "request_id": id, "error": "Provider disconnected"})
	m.handleBackendEvent(backendEvent{"event": "status", "request_id": id, "state": "ready", "busy": false})
	m.screen = screenChat
	m.dispatchNext()
	if !m.conversation().paused || strings.Contains(out.String(), `"text":"next"`) {
		t.Fatal(m.conversation())
	}
	m.conversation().paused = false
	m.pendingPlan = &planProposal{}
	m.dispatchNext()
	if strings.Contains(out.String(), `"text":"next"`) {
		t.Fatal("sent during plan decision")
	}
}

func TestInstructionsAndPalettePreserveDraft(t *testing.T) {
	m, _ := queueModel(t)
	m.input.SetValue("草稿")
	m.handleKey(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	for _, r := range "instr" {
		m.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	id := m.instructionRequest
	m.handleBackendEvent(backendEvent{"event": "instruction_source", "request_id": id, "path": "AGENTS.md"})
	m.handleBackendEvent(backendEvent{"event": "instruction_text", "request_id": id, "text": "Use short functions."})
	m.handleBackendEvent(backendEvent{"event": "instruction_text", "request_id": "stale", "text": "ignored"})
	if !strings.Contains(m.utilityView(), "short functions") || strings.Contains(m.utilityView(), "ignored") {
		t.Fatal(m.utilityView())
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.input.Value() != "草稿" {
		t.Fatal(m.input.Value())
	}
}

func TestSetupRetriesEditableModelAndPreservesEarlyDraft(t *testing.T) {
	m, out := queueModel(t)
	m.activeSessionID, m.backendReady = "", false
	m.input.SetValue("early draft")
	m.submit()
	m.selectConversation("global", "new")
	if m.input.Value() != "early draft" || out.Len() != 0 {
		t.Fatal(m.input.Value(), out.String())
	}
	m.onboardingKind = "new"
	m.handlePrompt(backendEvent{"kind": "model", "current": "auto"})
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.apiInput.Reset()
	m.handleKey(enter)
	if m.screen != screenModel || out.Len() != 0 {
		t.Fatal("empty model advanced setup")
	}
	m.apiInput.SetValue("example-model")
	m.handleKey(enter)
	m.handleBackendEvent(backendEvent{"event": "error", "code": "model_setup_failed", "error": "Try another model"})
	m.handleKey(enter)
	if m.screen != screenModel || !m.apiInput.Focused() || m.apiInput.Value() != "example-model" {
		t.Fatal("retry did not restore model editor")
	}
	m.openPermissions("ask")
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen == screenChat || !strings.Contains(out.String(), `"name":"model"`) {
		t.Fatal("back from permissions skipped setup", out.String())
	}
}

func TestNavigationWaitsForBoundSessionBeforeSendingQueuedInput(t *testing.T) {
	m, out := queueModel(t)
	m.activeScopeID = "project-a"
	old := m.conversation()
	old.queue = []string{"follow up in project A"}
	m.input.SetValue("draft in project A")
	m.navigation = []navigationGroup{{scope: "project", scopeID: "project-b", path: "/B",
		chats: []navigationChat{{id: "first", title: "project B chat"}}}}
	m.navigationFocused, m.navigationOpen = true, true
	for i, target := range m.navigationTargets() {
		if target.kind == "chat" {
			m.navigationIndex = i
		}
	}

	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(model)
	id := m.navigationRequest
	if id == "" || strings.Contains(out.String(), `"command":"submit"`) {
		t.Fatalf("dispatch before navigation acknowledgement: %s", out.String())
	}
	m.submit()
	if m.input.Value() != "draft in project A" || len(old.queue) != 1 {
		t.Fatal("early enter consumed source draft or queued text")
	}
	m.handleBackendEvent(backendEvent{"event": "navigation", "request_id": id, "active_session_id": "first", "active_scope_id": "project-b"})
	if m.input.Value() != "" || len(m.conversation().queue) != 0 {
		t.Fatal("same session ID in different workspaces shared input")
	}
	m.conversation().queue = []string{"follow up in project B"}
	m.handleBackendEvent(backendEvent{"event": "ready", "request_id": "other"})
	m.dispatchNext()
	if strings.Contains(out.String(), `"command":"submit"`) {
		t.Fatal("dispatch before matching ready")
	}
	m.handleBackendEvent(backendEvent{"event": "ready", "request_id": id, "session_id": "first"})
	m.dispatchNext()
	if len(old.queue) != 1 || old.draft != "draft in project A" || !strings.Contains(out.String(), "follow up in project B") || strings.Contains(out.String(), "follow up in project A") {
		t.Fatalf("follow-up delivered to the wrong conversation: %s", out.String())
	}
}

func TestBusyNavigationCannotDisturbTheTurn(t *testing.T) {
	m, out := queueModel(t)
	m.startTurn("active")
	id := m.activeTurn
	for _, name := range []string{"/new", "/project /other", "/session another"} {
		m.send("command", map[string]any{"name": name})
	}
	m.send("navigate", map[string]any{"action": "switch"})
	if m.activeTurn != id || m.navigationRequest != "" || strings.Count(out.String(), "\n") != 1 || m.screen == screenError {
		t.Fatal("busy navigation disturbed the turn", out.String())
	}
}

func TestFailedNavigationRetainsAndPausesSourceQueue(t *testing.T) {
	m, out := queueModel(t)
	m.conversation().queue = []string{"source follow-up"}
	m.send("command", map[string]any{"name": "/project /missing"})
	m.handleBackendEvent(backendEvent{"event": "error", "request_id": m.navigationRequest, "error": "cannot open project"})
	m.screen = screenChat
	m.dispatchNext()
	if m.navigationRequest != "" || !m.conversation().paused || len(m.conversation().queue) != 1 || strings.Contains(out.String(), `"command":"submit"`) {
		t.Fatalf("lost paused queue after navigation failed: %s", out.String())
	}
}

func TestRuntimeFailureAndCancellationPauseAfterVisibleReply(t *testing.T) {
	for _, kind := range []string{"turn.failed", "turn.cancelled"} {
		t.Run(kind, func(t *testing.T) {
			m, out := queueModel(t)
			m.startTurn("request")
			id := m.activeTurn
			m.conversation().queue = []string{"follow-up"}
			m.handleBackendEvent(backendEvent{"event": "runtime_event", "request_id": id, "runtime_event": map[string]any{"kind": kind}})
			m.handleBackendEvent(backendEvent{"event": "response", "request_id": id, "text": "The turn could not finish."})
			m.handleBackendEvent(backendEvent{"event": "status", "request_id": id, "state": "ready", "busy": false})
			m.dispatchNext()
			if !m.conversation().paused || len(m.conversation().queue) != 1 || strings.Count(out.String(), "\n") != 1 {
				t.Fatal("failed turn drained queued text", out.String())
			}
		})
	}
}

func TestAncillaryReplyAndRejectedSubmitKeepTurnOwnership(t *testing.T) {
	m, _ := queueModel(t)
	m.startTurn("query")
	id := m.activeTurn
	m.handleBackendEvent(backendEvent{"event": "response", "request_id": "info", "text": "command output"})
	if m.activeTurn != id || !m.busy {
		t.Fatal("command reply finished an unrelated turn")
	}
	m.handleBackendEvent(backendEvent{"event": "error", "request_id": id, "code": "busy", "error": "A turn is already running."})
	if m.activeTurn != "" || !m.conversation().paused {
		t.Fatal("rejected submit left queue waiting on a nonexistent worker")
	}
}

func TestSetupWaitClosesUnansweredTurn(t *testing.T) {
	m, _ := queueModel(t)
	m.startTurn("run report")
	m.handleBackendEvent(backendEvent{"event": "status", "request_id": m.activeTurn, "state": "waiting", "busy": false, "message": "Provider setup required."})
	m.handleBackendEvent(backendEvent{"event": "response", "request_id": "setup", "text": "Model configured."})
	if m.messages[1].streaming || m.messages[1].text != "Provider setup required." || len(m.messages) != 3 || !m.conversation().paused {
		t.Fatal(m.messages)
	}
}

func TestPlanRevisionCannotReplaceAStillRunningTurn(t *testing.T) {
	m, out := queueModel(t)
	m.startTurn("propose a plan")
	id := m.activeTurn
	m.openUtility("revision")
	m.startEditor("change step one")
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.handleKey(enter)
	if m.activeTurn != id || !m.editing || m.editor.Value() != "change step one" || strings.Count(out.String(), "\n") != 1 {
		t.Fatal("early revision replaced proposing turn")
	}
	m.handleBackendEvent(backendEvent{"event": "status", "request_id": id, "state": "ready", "busy": false})
	m.handleKey(enter)
	if m.activeTurn == id || !strings.Contains(out.String(), "change step one") {
		t.Fatal("idle revision did not send")
	}
}

func TestWheelPreservesQueueEditTarget(t *testing.T) {
	m, _ := queueModel(t)
	m.conversation().queue = []string{"one", "two"}
	m.openUtility("queue")
	m.utilityKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	u, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	m = u.(model)
	m.editor.SetValue("edited")
	m.utilityKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := strings.Join(m.conversation().queue, ","); got != "edited,two" {
		t.Fatal(got)
	}
}
