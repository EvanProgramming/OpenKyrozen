package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func setTestHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestOnboardingDistinguishesNewAndUpdatedInstall(t *testing.T) {
	setTestHome(t)
	fresh := initialModel("", true)
	if fresh.onboardingKind != "new" {
		t.Fatalf("fresh install was classified as %q", fresh.onboardingKind)
	}
	fresh.width, fresh.height, fresh.screen = 80, 24, screenOnboarding
	fresh.resize()
	if !strings.Contains(fresh.View().Content, "OpenKyrozen setup") {
		t.Fatal("fresh install did not render the themed welcome screen")
	}

	if err := os.MkdirAll(filepath.Dir(uiSettingsPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(uiSettings{LastSeenVersion: "2.0.3", OnboardingComplete: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(uiSettingsPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	updated := initialModel("", true)
	if updated.onboardingKind != "update" || updated.onboardingPreviousVersion != "2.0.3" {
		t.Fatalf("updated install was classified as %q from %q", updated.onboardingKind, updated.onboardingPreviousVersion)
	}
}

func TestOnboardingCompletionPersistsVersionAndReturnsToChat(t *testing.T) {
	setTestHome(t)
	m := initialModel("", true)
	m.screen, m.onboardingKind = screenOnboarding, "new"
	m.handleBackendEvent(backendEvent{"event": "onboarding_complete", "kind": "new"})
	if m.screen != screenChat || m.onboardingKind != "" {
		t.Fatalf("onboarding did not return to chat: screen=%s kind=%q", m.screen, m.onboardingKind)
	}
	settings := loadUISettings()
	if settings.LastSeenVersion != version || !settings.OnboardingComplete {
		t.Fatalf("onboarding completion was not persisted: %#v", settings)
	}
}

func TestReducerProjectsStreamingResponseTasksAndApproval(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height = 120, 40
	m.resize()
	m.handleBackendEvent(backendEvent{
		"event": "ready", "provider": "ollama", "model": "llama3.2", "workspace": "/tmp/workspace",
		"backup_path": "/tmp/openkyrozen.sqlite3.backup.1",
	})
	if m.provider != "ollama" || m.modelName != "llama3.2" || m.workspace != "/tmp/workspace" {
		t.Fatalf("ready event was not reduced: %#v", m)
	}
	if m.startupBackup != "/tmp/openkyrozen.sqlite3.backup.1" {
		t.Fatalf("migration backup was not shown during startup: %#v", m)
	}
	m.messages = append(m.messages, chatMessage{role: "assistant", streaming: true})
	m.handleBackendEvent(backendEvent{"event": "stream_delta", "text": "partial"})
	m.handleBackendEvent(backendEvent{"event": "response", "text": "complete"})
	if len(m.messages) != 1 || m.messages[0].text != "complete" || m.messages[0].streaming {
		t.Fatalf("stream response transition was not reduced: %#v", m.messages)
	}
	m.handleBackendEvent(backendEvent{"event": "tasks", "tasks": []any{
		map[string]any{"id": "t1", "description": "Inspect", "status": "running"},
	}})
	if len(m.tasks) != 1 || m.tasks[0].status != "running" {
		t.Fatalf("task event was not reduced: %#v", m.tasks)
	}
	m.handleBackendEvent(backendEvent{
		"event": "prompt", "kind": "approval", "request_id": "approval-1", "action": "git_push", "args": "origin main",
	})
	if m.screen != screenApproval || m.approvalID != "approval-1" {
		t.Fatalf("approval prompt was not reduced: %#v", m)
	}
}

func TestWorkingPlanRevisionsRenderRationaleSupersessionAndVerifiedProgress(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height, m.screen = 120, 40, screenChat
	m.workingPlan = parseWorkingPlan(map[string]any{
		"plan_id": "plan-1", "revision": 2, "status": "active",
		"reason": "Separate inspection from verification",
		"tasks": []any{
			map[string]any{"id": "old", "description": "Investigate all", "status": "cancelled", "superseded_by": []any{"inspect", "verify"}},
			map[string]any{"id": "inspect", "description": "Inspect source", "status": "pending", "supersedes": []any{"old"}},
			map[string]any{"id": "verify", "description": "Verify behavior", "status": "pending", "supersedes": []any{"old"}},
		},
	})
	view := strings.Join(m.taskDetailLines(), "\n")
	for _, want := range []string{"Working plan", "Separate", "verification", "superseded", "Replaced by", "Inspect", "Verify"} {
		if !strings.Contains(view, want) {
			t.Fatalf("working plan view omitted %q: %s", want, view)
		}
	}
	m.handleBackendEvent(backendEvent{"event": "task_update", "task_id": "inspect", "status": "succeeded"})
	if view = strings.Join(m.taskDetailLines(), "\n"); !strings.Contains(view, "verified") {
		t.Fatalf("successful task was not presented as verified: %s", view)
	}
}

func TestApprovalModalKeepsStructuredArgumentsScrollable(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height = 100, 30
	m.resize()
	value := strings.Repeat("x", 1800)
	m.handleBackendEvent(backendEvent{
		"event": "prompt", "kind": "approval", "request_id": "approval-long", "action": "write_file",
		"operation": map[string]any{"path": "src/long.txt", "content": value},
	})
	if !strings.Contains(m.approvalArgs, value) {
		t.Fatal("structured approval arguments were truncated")
	}
	m.approvalView.ScrollDown(20)
	if m.approvalView.YOffset() == 0 {
		t.Fatal("long approval arguments cannot be scrolled")
	}
}

func TestApprovalArgumentsRewrapAfterNarrowResize(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height = 120, 30
	m.approvalArgs = strings.Repeat("word ", 80)
	m.resize()
	wideLines := m.approvalView.TotalLineCount()
	m.width = 50
	m.resize()
	if m.approvalView.TotalLineCount() <= wideLines {
		t.Fatalf("approval arguments did not rewrap after resize: wide=%d narrow=%d", wideLines, m.approvalView.TotalLineCount())
	}
}

func TestApprovalModalReassemblesLongArgumentChunks(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height = 100, 30
	m.resize()
	first, middle, last := strings.Repeat("a", 8000), strings.Repeat("b", 8000), strings.Repeat("c", 8000)
	m.handleBackendEvent(backendEvent{
		"event": "prompt", "kind": "approval", "request_id": "approval-chunks", "action": "write_file",
		"args": first, "args_chunks": []any{first, middle, last}, "args_truncated": true,
	})
	if m.approvalArgs != first+middle+last {
		t.Fatal("approval view did not reassemble the complete argument")
	}
	m.approvalView.ScrollDown(20)
	if m.approvalView.YOffset() == 0 {
		t.Fatal("chunked approval arguments cannot be scrolled")
	}
}

func TestApprovalDetailEventsAppendOnlyToMatchingRequest(t *testing.T) {
	m := initialModel(".", false)
	m.approvalID = "approval-1"
	m.approvalArgs = "first"
	m.handleBackendEvent(backendEvent{"event": "approval_detail", "request_id": "stale", "text": " ignored"})
	if m.approvalArgs != "first" {
		t.Fatal("stale approval detail changed the active request")
	}
	m.handleBackendEvent(backendEvent{"event": "approval_detail", "request_id": "approval-1", "text": " second"})
	if m.approvalArgs != "first second" {
		t.Fatalf("approval detail was not appended: %q", m.approvalArgs)
	}
}

func TestApprovalChunksPreserveWhitespaceAndWaitForCompleteDetails(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height = 100, 30
	m.resize()
	first := "content:" + strings.Repeat(" ", 8000)
	second := strings.Repeat(" ", 8000) + "tail"
	m.handleBackendEvent(backendEvent{
		"event": "prompt", "kind": "approval", "request_id": "approval-stream",
		"action": "write_file", "args": first, "details_complete": false,
	})
	if m.approvalArgs != first || m.approvalDetailsComplete {
		t.Fatal("incomplete approval prompt was altered or marked complete")
	}
	m.handleBackendEvent(backendEvent{
		"event": "approval_detail", "request_id": "approval-stream", "text": second,
	})
	if m.approvalArgs != first+second || m.approvalDetailsComplete {
		t.Fatal("approval detail chunks were not concatenated verbatim")
	}
	buffer := &bytes.Buffer{}
	m.bridge = &bridge{stdin: bufio.NewWriter(buffer)}
	_, quit := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if quit || buffer.Len() != 0 {
		t.Fatal("TUI sent approval before receiving complete details")
	}
	m.handleBackendEvent(backendEvent{"event": "approval_detail_complete", "request_id": "approval-stream"})
	if !m.approvalDetailsComplete {
		t.Fatal("correlated completion event did not unlock approval")
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	var response map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buffer.Bytes()), &response); err != nil {
		t.Fatal(err)
	}
	if response["command"] != "approval_response" || response["approved"] != true {
		t.Fatalf("complete approval response was not sent: %#v", response)
	}
}

func TestRestartEventQuitsForLauncherRelaunch(t *testing.T) {
	m := initialModel(".", false)
	updated, cmd := m.Update(backendLineMsg{event: backendEvent{"event": "restart"}})
	m = updated.(model)
	if !m.restart || m.status != "Restarting…" {
		t.Fatalf("restart event was not reduced: %#v", m)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("restart event did not quit the TUI")
	}
}

func TestBackendWaitBatchesBufferedEvents(t *testing.T) {
	b := &bridge{events: make(chan backendLineMsg, 3)}
	for _, event := range []string{"status", "stream_delta", "response"} {
		b.events <- backendLineMsg{event: backendEvent{"event": event}}
	}
	close(b.events)

	message, ok := waitBackend(b)().(backendEventsMsg)
	if !ok || len(message.lines) != 3 {
		t.Fatalf("buffered backend events were not batched: %#v", message)
	}
}

func TestBackendWaitStopsBatchAtUpdateNotification(t *testing.T) {
	b := &bridge{events: make(chan backendLineMsg, 2)}
	b.events <- backendLineMsg{event: backendEvent{"event": "status", "state": "updating", "message": "Updating OpenKyrozen…"}}
	b.events <- backendLineMsg{event: backendEvent{"event": "restart"}}

	message, ok := waitBackend(b)().(backendEventsMsg)
	if !ok || len(message.lines) != 1 || !isUpdateStatus(message.lines[0]) {
		t.Fatalf("update notification was not a batch barrier: %#v", message)
	}
}

func TestUpdatingLocksInputButKeepsEmergencyQuit(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 80, 24
	m.screen = screenChat
	updated, _ := m.Update(backendLineMsg{event: backendEvent{
		"event": "status", "state": "updating", "message": "Updating OpenKyrozen…",
	}})
	m = updated.(model)
	if m.screen != screenUpdating || !m.updateInProgress || !strings.Contains(m.View().Content, "Updating OpenKyrozen") {
		t.Fatalf("update lock notification was not rendered: %#v", m)
	}
	before := m.input.Value()
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter}); quit || m.input.Value() != before {
		t.Fatal("normal input was accepted while the update lock was active")
	}
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); !quit {
		t.Fatal("Ctrl+C was not preserved as an emergency quit")
	}
}

func TestToolDetailsAreHiddenByDefaultAndPersistWhenEnabled(t *testing.T) {
	setTestHome(t)
	m := initialModel("", true)
	m.handleBackendEvent(backendEvent{"event": "tool_receipt", "receipt": map[string]any{
		"action": "read_file", "result": "secret file contents", "success": true,
	}})
	m.handleBackendEvent(backendEvent{"event": "tool_receipt", "receipt": map[string]any{
		"action": "inspect_config", "result": "api_key=super-secret", "success": true,
	}})
	hidden := testHistory(&m, 100)
	if !strings.Contains(hidden, "read_file") || strings.Contains(hidden, "secret file contents") || strings.Contains(hidden, "super-secret") {
		t.Fatalf("tool receipt default visibility is unsafe: %q", hidden)
	}
	m.screen = screenSettings
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: tea.KeySpace}); quit || !m.showToolDetails {
		t.Fatal("settings toggle did not enable tool details")
	}
	m.screen = screenChat
	shown := testHistory(&m, 100)
	if !strings.Contains(shown, "secret file contents") || strings.Contains(shown, "super-secret") || !strings.Contains(shown, "api_key=<redacted>") {
		t.Fatalf("enabled tool details were not rendered: %q", shown)
	}
	if loaded := loadUISettings(); !loaded.ShowToolDetails {
		t.Fatal("tool detail setting was not persisted")
	}
	if fresh := initialModel("", true); !fresh.showToolDetails {
		t.Fatal("persisted tool detail setting was not loaded")
	}
}

func TestSettingsSlashCommandOpensLocalScreen(t *testing.T) {
	m := initialModel("", true)
	m.screen = screenChat
	m.input.SetValue("  /settings")
	m.submit()
	if m.screen != screenSettings || m.input.Value() != "" {
		t.Fatalf("/settings was not handled locally: screen=%s input=%q", m.screen, m.input.Value())
	}
}

func TestSettingsExposeInteractionControlsAndKeepCommandDispatch(t *testing.T) {
	setTestHome(t)
	m := initialModel("", true)
	m.width, m.height, m.screen = 100, 30, screenSettings
	m.applyInteraction(map[string]any{
		"preference_mode": "plan",
		"fast_backend":    "kev",
		"decision_assist": map[string]any{"backend": "jev", "kev_private_consent": false},
	})
	view := m.View().Content
	for _, want := range []string{"Show tool details", "Interaction mode", "System One backend", "Decision Assist", "Kev private context", "Main model", "AUTO (simple / complex)", "PLAN", "KEV", "JEV"} {
		if !strings.Contains(view, want) {
			t.Fatalf("settings omitted %q: %s", want, view)
		}
	}

	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	m.settingsIdx = 1
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: tea.KeyRight}); quit {
		t.Fatal("settings interaction mode change unexpectedly quit")
	}
	var command map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &command); err != nil {
		t.Fatalf("settings did not send valid command: %v", err)
	}
	if command["command"] != "command" || command["name"] != "mode" || command["args"] != "agent" {
		t.Fatalf("settings sent unexpected mode command: %#v", command)
	}
}

func TestMainModelPromptUsesVisibleUnmaskedInputAndDispatchesChoice(t *testing.T) {
	m := initialModel("", true)
	m.screen = screenSettings
	m.handleBackendEvent(backendEvent{"event": "prompt", "kind": "model", "current": "auto", "message": "Installed Ollama models: qwen3:8b"})
	if m.screen != screenModel || m.apiInput.EchoMode != textinput.EchoNormal {
		t.Fatalf("model prompt is not visible: screen=%s echo=%v", m.screen, m.apiInput.EchoMode)
	}
	if m.modelPromptMessage != "Installed Ollama models: qwen3:8b" {
		t.Fatal("installed Ollama model suggestions were not shown")
	}
	m.apiInput.SetValue("qwen3:8b")
	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter}); quit {
		t.Fatal("model selection unexpectedly quit")
	}
	var command map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &command); err != nil {
		t.Fatalf("model selection did not send valid command: %v", err)
	}
	if command["name"] != "model" || command["args"].(map[string]any)["model"] != "qwen3:8b" {
		t.Fatalf("unexpected model command: %#v", command)
	}
}

func TestCustomProviderPromptMasksKeysAndSubmitsInput(t *testing.T) {
	m := initialModel("", true)
	m.handleBackendEvent(backendEvent{"event": "prompt", "kind": "custom_provider", "message": "Optional API key", "secret": true})
	if m.screen != screenCustomProvider || m.apiInput.EchoMode != textinput.EchoPassword {
		t.Fatalf("custom key prompt is not masked: screen=%s echo=%v", m.screen, m.apiInput.EchoMode)
	}
	m.apiInput.SetValue("private-token")
	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	var command map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &command); err != nil {
		t.Fatalf("custom provider value was not submitted: %v", err)
	}
	args := command["args"].(map[string]any)
	if command["name"] != "custom-provider" || args["action"] != "input" || args["value"] != "private-token" {
		t.Fatalf("unexpected custom provider input command: %#v", command)
	}
}

func TestUsageEventAppearsInChatAndSettings(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 110, 24
	m.screen = screenChat
	m.handleBackendEvent(backendEvent{"event": "ready", "provider": "deepseek", "model": "deepseek-chat"})
	m.handleBackendEvent(backendEvent{
		"event": "usage", "scope": "workspace", "attempts": 3,
		"prompt_tokens": 1200, "completion_tokens": 800, "reasoning_tokens": 100,
		"cost_picos": 12500000000,
	})
	m.resize()
	chat := m.View().Content
	if !strings.Contains(chat, "deepseek-chat") || strings.Contains(chat, "2.1K TOK") || strings.Contains(chat, "$0.01") {
		t.Fatalf("chat did not keep model and detailed usage in their respective views: %s", chat)
	}
	if got := lipgloss.Height(m.chatHeader()); got != 1 {
		t.Fatalf("context bar rendered %d rows, want 1", got)
	}
	m.screen = screenSettings
	settings := m.View().Content
	if !strings.Contains(settings, "Session") || !strings.Contains(settings, "Memory") || !strings.Contains(settings, "workspace") {
		t.Fatalf("settings did not show session details: %s", settings)
	}
}

func TestChatFitsResponsiveTerminalSizes(t *testing.T) {
	for _, size := range [][2]int{{60, 16}, {80, 24}, {110, 24}, {140, 40}} {
		assertChatFits(t, size[0], size[1])
	}
}

func TestChatFitsArbitraryTerminalSizes(t *testing.T) {
	for width := 1; width <= 160; width++ {
		for height := 1; height <= 50; height++ {
			assertChatFits(t, width, height)
		}
	}
}

func TestChatFitsLargeAndFullScreenTerminalSizes(t *testing.T) {
	widths := []int{1, 2, 3, 4, 5, 10, 20, 39, 40, 59, 60, 79, 80, 99, 100, 109, 110, 119, 120, 140, 160, 200, 240, 300, 400, 512, 800}
	heights := []int{1, 2, 3, 4, 5, 8, 12, 15, 16, 17, 23, 24, 30, 40, 50, 60, 80, 100, 120, 160, 200}
	for _, width := range widths {
		for _, height := range heights {
			assertChatFits(t, width, height)
		}
	}
	for _, size := range [][2]int{{1920, 1080}, {2560, 1440}} {
		assertChatFits(t, size[0], size[1])
	}
}

func TestSmallChatKeepsComposerAndFooterVisible(t *testing.T) {
	for _, size := range [][2]int{{20, 8}, {30, 10}, {60, 12}, {60, 16}} {
		m := initialModel("", true)
		m.width, m.height, m.screen = size[0], size[1], screenChat
		m.provider, m.modelName = "deepseek", "deepseek-chat"
		m.resize()
		content := m.View().Content
		if !strings.Contains(content, "Kyrozen") {
			t.Fatalf("terminal %dx%d hid the composer: %s", size[0], size[1], content)
		}
		if !strings.Contains(content, "send") {
			t.Fatalf("terminal %dx%d hid the footer: %s", size[0], size[1], content)
		}
	}
}

func TestPasteMsgReachesChatComposer(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height, m.screen = 80, 24, screenChat
	m.resize()
	updated, _ := m.Update(tea.PasteMsg{Content: `/attach "/tmp/file with spaces.png"`})
	m = updated.(model)
	if got := m.input.Value(); got != `/attach "/tmp/file with spaces.png"` {
		t.Fatalf("paste was not delivered to the composer: %q", got)
	}
}

func assertChatFits(t *testing.T, width, height int) {
	t.Helper()
	m := initialModel("", true)
	m.width, m.height = width, height
	m.screen = screenChat
	m.provider, m.modelName = "deepseek", "deepseek-chat"
	m.messages = []chatMessage{{role: "assistant", text: "A response that must remain readable at every terminal size."}}
	m.activeScopeID, m.activeSessionID = "scope-project", "chat-project"
	m.navigation = []navigationGroup{
		{scope: "global", scopeID: "global", name: "No Project", chats: []navigationChat{{id: "chat-global", title: "Global chat"}}},
		{scope: "project", scopeID: "scope-project", name: "Example Project", chats: []navigationChat{{id: "chat-project", title: "Project chat"}}},
	}
	m.resize()
	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != height {
		t.Fatalf("terminal %dx%d rendered %d rows", width, height, len(lines))
	}
	for index, line := range lines {
		if renderedWidth := lipgloss.Width(line); renderedWidth > width {
			t.Fatalf("terminal %dx%d line %d is %d cells wide", width, height, index, renderedWidth)
		}
	}
}

func TestActivityRailCannotPushComposerOffscreen(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 120, 30
	m.screen = screenChat
	m.provider, m.modelName = "deepseek", "deepseek-v4-flash"
	for index := 0; index < 5; index++ {
		m.tasks = append(m.tasks, taskItem{id: fmt.Sprintf("task-%d", index), description: "Task details", status: "completed"})
	}
	m.resize()
	content := m.View().Content
	if !strings.Contains(content, "/ Commands") {
		t.Fatalf("footer was pushed below a 120x30 terminal: %s", content)
	}
	if !strings.Contains(content, "Kyrozen anything") {
		t.Fatalf("composer was not rendered at a 120x30 terminal: %s", content)
	}
}

func TestProjectChatSidebarExposesCreationAndKeepsSelectedChatVisible(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height, m.screen = 120, 24, screenChat
	m.navigationFocused = true
	for project := 0; project < 8; project++ {
		group := navigationGroup{scopeID: fmt.Sprintf("scope-%d", project), name: fmt.Sprintf("Project %d", project)}
		for chat := 0; chat < 3; chat++ {
			group.chats = append(group.chats, navigationChat{id: fmt.Sprintf("chat-%d-%d", project, chat), title: fmt.Sprintf("Chat %d", chat)})
		}
		m.navigation = append(m.navigation, group)
	}
	m.activeScopeID, m.activeSessionID = "scope-7", "chat-7-2"
	eventGroups := make([]any, 0, len(m.navigation))
	for _, group := range m.navigation {
		chats := make([]any, 0, len(group.chats))
		for _, chat := range group.chats {
			chats = append(chats, map[string]any{"session_id": chat.id, "title": chat.title})
		}
		eventGroups = append(eventGroups, map[string]any{"scope_id": group.scopeID, "name": group.name, "chats": chats})
	}
	m.applyNavigation(backendEvent{"active_scope_id": m.activeScopeID, "active_session_id": m.activeSessionID, "groups": eventGroups})
	view := m.navigationSidebar(m.width, m.historyHeight())
	for _, text := range []string{"N new chat", "P new project", "Project 7", "Chat 2"} {
		if !strings.Contains(view, text) {
			t.Fatalf("vertical project/chat navigation lost %q: %s", text, view)
		}
	}
}

func TestNavigationDeletionRequiresConfirmationAndCanBeCancelled(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height, m.screen = 100, 30, screenChat
	m.navigationFocused = true
	m.navigation = []navigationGroup{
		{scope: "global", scopeID: "global", name: "No Project", chats: []navigationChat{{id: "chat-global", title: "Global"}}},
		{scope: "project", scopeID: "scope-project", name: "Project", path: "/tmp/project", chats: []navigationChat{{id: "chat-project", title: "Project chat"}}},
	}
	m.navigationIndex = 3
	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	m.handleKey(tea.KeyPressMsg{Code: 'd'})
	if string(m.screen) != "delete_confirm" || !strings.Contains(m.View().Content, "Project chat") {
		t.Fatalf("deletion confirmation did not identify the selected chat: screen=%s view=%s", m.screen, m.View().Content)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenChat || sent.Len() != 0 {
		t.Fatalf("cancelling deletion changed state or sent a command: screen=%s sent=%q", m.screen, sent.String())
	}
}

func TestNavigationProjectRowCanBeDeleted(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 100, 30
	m.screen, m.navigationFocused = screenChat, true
	m.navigation = []navigationGroup{
		{scope: "global", scopeID: "global", name: "No Project"},
		{scope: "project", scopeID: "scope-project", name: "Project", path: "/tmp/project"},
	}
	m.navigationIndex = 1
	m.handleKey(tea.KeyPressMsg{Code: 'd'})
	if string(m.screen) != "delete_confirm" || m.pendingDeleteKind != "delete_project" ||
		!strings.Contains(m.View().Content, "/tmp/project") {
		t.Fatalf("project row did not enter project delete confirmation: screen=%s kind=%q", m.screen, m.pendingDeleteKind)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenChat {
		t.Fatalf("cancelling project deletion left the confirmation open: screen=%s", m.screen)
	}
}

func TestInteractionCardsRestoreModeQuestionAndPlan(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height = 120, 40
	m.resize()
	m.handleBackendEvent(backendEvent{"event": "interaction", "interaction": map[string]any{
		"preference_mode": "plan", "effective_mode": "plan", "pending_question": map[string]any{
			"request_id": "question-1", "questions": []any{map[string]any{
				"id": "scope", "header": "Scope", "prompt": "Which target?", "choices": []any{
					map[string]any{"id": "core", "label": "Core", "description": "Small scope"},
					map[string]any{"id": "all", "label": "All", "description": "Broad scope"},
				},
			}},
		}, "pending_plan": map[string]any{
			"plan_id": "plan-under-question", "version": float64(1), "title": "Earlier plan",
			"summary": "Question takes priority.", "steps": []any{map[string]any{
				"id": "step-1", "title": "Wait", "description": "Resolve the question.", "acceptance": []any{"Answered"},
			}},
		},
	}})
	if m.screen != screenQuestion || m.interactionMode != "plan" || m.pendingQuestion == nil {
		t.Fatalf("question interaction was not reduced: %#v", m)
	}
	if card := m.modal(""); !strings.Contains(card, "Which target?") || !strings.Contains(card, "Other") || !strings.Contains(card, "Skip") {
		t.Fatalf("question card is incomplete: %s", card)
	}
	m.handleBackendEvent(backendEvent{"event": "interaction", "interaction": map[string]any{
		"preference_mode": "plan", "effective_mode": "plan", "pending_question": nil,
		"pending_plan": map[string]any{"plan_id": "plan-1", "version": float64(2), "title": "Feature", "summary": "Implement safely.", "steps": []any{
			map[string]any{"id": "step-1", "title": "Implement", "description": "Make the change.", "acceptance": []any{"Tests pass"}},
		}},
	}})
	if m.screen != screenPlan || m.pendingPlan == nil || m.pendingPlan.version != 2 {
		t.Fatalf("plan interaction was not reduced: %#v", m)
	}
	if card := m.modal(""); !strings.Contains(card, "Feature") || !strings.Contains(card, "Tests pass") || !strings.Contains(card, "accept") {
		t.Fatalf("plan card is incomplete: %s", card)
	}
}

func TestPlanAcceptActionCarriesReviewedFingerprint(t *testing.T) {
	m := initialModel(".", false)
	m.width, m.height, m.screen = 100, 30, screenPlan
	m.pendingPlan = &planProposal{planID: "plan-1", fingerprint: "reviewed-fingerprint", version: 2}
	var sent bytes.Buffer
	m.bridge = &bridge{stdin: bufio.NewWriter(&sent)}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	var payload map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["fingerprint"] != "reviewed-fingerprint" {
		t.Fatalf("plan accept omitted reviewed fingerprint: %#v", payload)
	}
}

func TestReducedMotionSkipsSplashAndBackgroundFillsWindow(t *testing.T) {
	m := initialModel("", true)
	m.reducedMotion = true
	m.width, m.height = 48, 12
	updated, _ := m.Update(tickMsg{})
	m = updated.(model)
	if m.screen != screenChat {
		t.Fatalf("reduced-motion splash did not finish: %s", m.screen)
	}
	view := m.View()
	if view.Content == "" || len(view.Content) < 12 {
		t.Fatal("window view was not rendered with a background")
	}
}

func TestThinkingCoalescesAndStreamingTextIsMarked(t *testing.T) {
	m := initialModel("", false)
	m.messages = []chatMessage{{role: "user", text: "hello"}}
	m.handleBackendEvent(backendEvent{"event": "thinking", "text": "Inspecting"})
	m.handleBackendEvent(backendEvent{"event": "thinking", "text": "Planning"})
	if len(m.messages) != 1 || m.thinkingText != "Planning" {
		t.Fatalf("thinking events were appended instead of coalesced: %#v", m)
	}
	m.messages = append(m.messages, chatMessage{role: "assistant", streaming: true})
	if !strings.Contains(testHistory(&m, 60), "▌") {
		t.Fatal("stream is missing its cursor")
	}
}

func TestStreamingAssistantSkipsMarkdownUntilResponse(t *testing.T) {
	m := initialModel("", true)
	m.messages = []chatMessage{{role: "assistant", text: "**bold**", streaming: true}}

	streaming := testHistory(&m, 60)
	if !strings.Contains(streaming, "**bold**") {
		t.Fatalf("streaming output was parsed as Markdown: %q", streaming)
	}
	if m.messages[0].renderedWidth != 0 {
		t.Fatal("streaming output populated the completed-message render cache")
	}

	m.handleBackendEvent(backendEvent{"event": "response", "text": "**bold**"})
	completed := testHistory(&m, 60)
	if strings.Contains(completed, "**bold**") || m.messages[0].renderedWidth == 0 {
		t.Fatalf("completed output did not render Markdown once: %q", completed)
	}
	rendered := m.messages[0].rendered
	testHistory(&m, 60)
	if m.messages[0].rendered != rendered {
		t.Fatal("completed Markdown render was not reused")
	}
}

func TestToolReceiptsKeepSemanticStatus(t *testing.T) {
	m := initialModel("", false)
	m.handleBackendEvent(backendEvent{"event": "tool_receipt", "receipt": map[string]any{
		"action": "run_cmd", "result": "permission denied", "success": false, "failure": "approval_denied",
	}})
	if len(m.messages) != 1 || m.messages[0].status != "blocked" || strings.Contains(m.messages[0].text, "✓") {
		t.Fatalf("tool receipt did not preserve semantic status: %#v", m.messages)
	}
}

func TestTaskStateTransition(t *testing.T) {
	m := initialModel("", false)
	m.tasks = []taskItem{{id: "t1", description: "Build", status: "running"}}
	m.handleBackendEvent(backendEvent{"event": "tasks", "tasks": []any{map[string]any{"id": "t1", "description": "Build", "status": "succeeded"}}})
	if m.taskFlashID != "t1" || m.taskFlashTick == 0 {
		t.Fatal("task completion was lost")
	}
}

func TestFullWidthConversationAtEveryBreakpoint(t *testing.T) {
	for _, width := range []int{60, 80, 120, 160} {
		m := initialModel("", true)
		m.width, m.height = width, 30
		m.resize()
		if m.view.width != width || m.view.height < 24 {
			t.Fatalf("%d columns: transcript is %dx%d", width, m.view.width, m.view.height)
		}
		for _, noise := range []string{"PROJECT GRAPH", "PROJECTS & CHATS", "No active tasks"} {
			if strings.Contains(m.View().Content, noise) {
				t.Fatalf("conversation contains %s", noise)
			}
		}
	}
}

func TestEmptyChatIsReadyForText(t *testing.T) {
	m := initialModel("/tmp/payments", false)
	m.width, m.height = 120, 30
	m.resize()
	if m.screen != screenChat || !m.input.Focused() {
		t.Fatal("composer not ready")
	}
	view := m.View().Content
	for _, want := range []string{"OpenKyrozen", "payments", "Kyrozen anything", "Enter send"} {
		if !strings.Contains(view, want) {
			t.Fatal(want)
		}
	}
	if m.view.View() != "" {
		t.Fatal("empty chat should have a quiet transcript")
	}
}

func TestFocusedCockpitDoesNotDuplicateModelTelemetry(t *testing.T) {
	m := initialModel("/tmp/workspace", true)
	m.width, m.height, m.screen = 140, 40, screenChat
	m.modelName = "deepseek-v4-flash"
	m.usageScope, m.usageAttempts = "workspace", 4
	m.usagePromptTokens, m.usageCompletionTokens, m.usageReasoningTokens = 5400, 1800, 620
	m.resize()
	view := m.View().Content
	if got := strings.Count(view, "deepseek-v4-flash"); got != 1 {
		t.Fatalf("model telemetry appeared %d times, want once: %s", got, view)
	}
	if got := strings.Count(view, "7.8K TOK"); got != 0 || strings.Contains(view, "4 calls · workspace") {
		t.Fatalf("session usage hierarchy is incomplete or duplicated: %s", view)
	}
}

func TestFocusedCockpitPaletteAndModalUseUnifiedFrame(t *testing.T) {
	m := initialModel("", true)
	m.palette = commandMatches("/")
	palette := m.paletteView(80)
	if !strings.Contains(palette, "╭") || !strings.Contains(palette, "Commands") {
		t.Fatalf("command palette lost the cockpit frame: %s", palette)
	}
	m.width, m.height, m.screen = 80, 24, screenApproval
	m.approvalTool = "run_cmd"
	m.resize()
	modal := m.View().Content
	if !strings.Contains(modal, "─") || !strings.Contains(modal, "Approval required") {
		t.Fatalf("approval modal lost the cockpit frame: %s", modal)
	}
}

func TestRenderedChatFitsSmallWindow(t *testing.T) {
	m := initialModel("", false)
	m.width, m.height = 60, 16
	m.screen = screenChat
	m.messages = []chatMessage{{role: "user", text: strings.Repeat("question ", 12)}, {role: "assistant", text: "A **bright** answer with a readable body."}}
	m.resize()
	for index, line := range strings.Split(m.View().Content, "\n") {
		if width := lipgloss.Width(line); width > m.width {
			t.Fatalf("chat line %d is %d cells wide at width %d", index, width, m.width)
		}
	}
}

func TestGraphStateRendersWideNarrowAndExplorer(t *testing.T) {
	m := initialModel("", false)
	m.handleBackendEvent(backendEvent{"event": "graph_state", "graph": map[string]any{
		"status": "ready", "nodes": float64(2), "edges": float64(1), "communities": float64(2),
		"mini": map[string]any{
			"nodes": []any{
				map[string]any{"id": "a", "label": "main", "community": float64(0), "degree": float64(1), "source": "main.py"},
				map[string]any{"id": "b", "label": "tools", "community": float64(1), "degree": float64(1), "source": "tools.py"},
			},
			"edges": []any{map[string]any{"source": "a", "target": "b", "relation": "calls"}},
		},
	}})
	m.width, m.height = 140, 40
	m.resize()
	if rail := m.graphExplorer(); !strings.Contains(rail, "Project graph") || !strings.Contains(rail, "2 nodes") {
		t.Fatalf("wide graph rail is incomplete: %s", rail)
	}
	m.width = 80
	if compact := m.graphCompact(); !strings.Contains(compact, "READY") || !strings.Contains(compact, "2 nodes") {
		t.Fatalf("narrow graph state is incomplete: %s", compact)
	}
	m.screen = screenGraph
	if view := m.graphExplorer(); !strings.Contains(view, "main") || !strings.Contains(view, "neighbors") {
		t.Fatalf("graph explorer is incomplete: %s", view)
	}
	m.height = 24
	if view := m.graphExplorer(); !strings.Contains(view, "Esc close") {
		t.Fatalf("graph explorer controls were clipped in a short terminal: %s", view)
	}
}

func TestGraphKeyboardAndMouseControlsStayBounded(t *testing.T) {
	m := initialModel("", false)
	m.screen = screenGraph
	m.graph = graphSnapshot{status: "ready", communities: 2, miniNodes: []graphNode{{id: "a", label: "a"}, {id: "b", label: "b"}}}
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(model)
	if m.graphSelected != 1 {
		t.Fatal("down did not move graph selection")
	}
	updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	m = updated.(model)
	if m.graphZoom != 1 {
		t.Fatal("mouse wheel did not zoom graph")
	}
	for range 20 {
		updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		m = updated.(model)
	}
	if m.graphZoom != -1 {
		t.Fatalf("graph zoom escaped its lower bound: %d", m.graphZoom)
	}
}

func TestMouseWheelStaysInsideViewportAndPreservesManualScroll(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 80, 24
	m.screen = screenChat
	m.messages = []chatMessage{{role: "assistant", text: strings.Repeat("- line of transcript\n", 80)}}
	m.resize()
	m.view.GotoBottom()
	m.followTail = true

	beforeWheel := m.view.YOffset()
	updated, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	m = updated.(model)
	if beforeWheel-m.view.YOffset() != mouseWheelScrollStep {
		t.Fatalf("mouse wheel did not use the configured fast step: before=%d after=%d", beforeWheel, m.view.YOffset())
	}
	if m.followTail || m.view.AtBottom() {
		t.Fatal("mouse wheel did not move the transcript away from the bottom")
	}

	m.handleBackendEvent(backendEvent{"event": "stream_delta", "text": "more output"})
	if m.followTail {
		t.Fatal("streaming output overrode the user's manual scroll position")
	}
	if got := m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Fatalf("TUI is not capturing cell-motion mouse input: %v", got)
	}
}

func TestStreamingPreservesManualViewportOffset(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 80, 24
	m.screen = screenChat
	m.messages = []chatMessage{{role: "assistant", text: strings.Repeat("- line of transcript\n", 100)}}
	m.resize()
	m.view.GotoBottom()
	m.followTail = true
	m.view.ScrollUp(mouseWheelScrollStep * 3)
	m.followTail = false
	before := m.view.YOffset()
	updated, _ := m.Update(backendLineMsg{event: backendEvent{"event": "stream_delta", "text": "more output"}})
	m = updated.(model)
	if m.followTail || m.view.YOffset() != before {
		t.Fatalf("streaming changed the manually selected viewport offset: before=%d after=%d", before, m.view.YOffset())
	}
	m.height = 10
	m.resize()
	if m.view.PastBottom() {
		t.Fatal("resize left the viewport beyond the available content")
	}
}

func TestModalContentFitsSmallWindow(t *testing.T) {
	m := initialModel("", false)
	m.width, m.height = 60, 16
	m.screen = screenApproval
	m.approvalTool = "run_cmd"
	m.approvalArgs = strings.Repeat("path/to/workspace ", 5)
	m.resize()
	for index, line := range strings.Split(m.View().Content, "\n") {
		if width := lipgloss.Width(line); width > m.width {
			t.Fatalf("modal line %d is %d cells wide at width %d", index, width, m.width)
		}
	}
}

func TestOnboardingSelfLearningModalStaysCompact(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height, m.screen = 117, 35, screenSelfLearning
	m.onboardingSelfLearning = true
	m.features = []featureItem{{name: "auto_learn_conversations", description: "Extract durable facts"}}
	m.resize()

	modal := m.modal("")
	if !strings.Contains(modal, "Choose self-learning") || !strings.Contains(modal, "Local Qwen2.5") {
		t.Fatalf("onboarding choice screen is incomplete: %s", modal)
	}
	if strings.Contains(modal, "auto_learn_conversations") {
		t.Fatalf("onboarding rendered the full feature catalog: %s", modal)
	}
	if height := lipgloss.Height(modal); height > m.height {
		t.Fatalf("onboarding modal rendered %d rows for a %d-row terminal", height, m.height)
	}
	for index, line := range strings.Split(modal, "\n") {
		if width := lipgloss.Width(line); width > m.width {
			t.Fatalf("onboarding modal line %d is %d cells wide at width %d", index, width, m.width)
		}
	}

	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	m.featureKey("enter")
	if m.features[0].enabled {
		t.Fatal("Enter toggled a feature instead of continuing onboarding")
	}
	if !strings.Contains(sent.String(), `"mode":"local"`) || !strings.Contains(sent.String(), `"onboarding":true`) {
		t.Fatalf("Enter did not continue with the selected onboarding mode: %s", sent.String())
	}

	m.onboardingSelfLearning = false
	if normal := m.modal(""); !strings.Contains(normal, "auto_learn_conversations") {
		t.Fatal("normal self-learning settings lost the feature catalog")
	}
}

func TestUpdateAndSettingsViewsFitSmallWindow(t *testing.T) {
	for _, screen := range []screen{screenUpdating, screenSettings} {
		m := initialModel("", true)
		m.width, m.height = 60, 16
		m.screen = screen
		m.updateInProgress = screen == screenUpdating
		m.status = "Updating OpenKyrozen…"
		m.resize()
		for index, line := range strings.Split(m.View().Content, "\n") {
			if width := lipgloss.Width(line); width > m.width {
				t.Fatalf("%s line %d is %d cells wide at width %d", screen, index, width, m.width)
			}
		}
	}
}

func TestLongPlanModalScrollsAndKeepsActionsVisible(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 80, 16
	m.screen = screenPlan
	m.pendingPlan = &planProposal{planID: "plan-1", version: 1, title: "Long plan", summary: strings.Repeat("summary ", 20)}
	for index := range 8 {
		m.pendingPlan.steps = append(m.pendingPlan.steps, planStep{
			title:       fmt.Sprintf("Step %d", index+1),
			description: strings.Repeat("detailed work ", 8),
			acceptance:  []string{fmt.Sprintf("criterion-%d", index+1)},
		})
	}
	m.resize()

	first := m.View().Content
	if !strings.Contains(first, "A / Enter  accept") || !strings.Contains(first, "PgUp/PgDn scroll") {
		t.Fatalf("plan actions or scroll hint were clipped: %s", first)
	}
	if strings.Contains(first, "criterion-8") {
		t.Fatal("long plan unexpectedly fit without scrolling")
	}

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	m = updated.(model)
	last := m.View().Content
	if !strings.Contains(last, "criterion-8") || !strings.Contains(last, "A / Enter  accept") {
		t.Fatalf("last plan page or actions were not visible after scrolling: %s", last)
	}
	if got := len(strings.Split(last, "\n")); got != m.height {
		t.Fatalf("plan view rendered %d rows for a %d-row terminal", got, m.height)
	}
}

func TestEffectiveAgentModeIsProminentDuringPlanExecution(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 125, 39
	m.screen = screenChat
	m.applyInteraction(map[string]any{
		"preference_mode": "plan",
		"effective_mode":  "agent",
		"fast_backend":    "kev",
	})
	m.resize()
	view := m.View().Content
	if !strings.Contains(view, "plan → agent") {
		t.Fatalf("header did not show effective Agent mode: %s", view)
	}

}

func TestProviderKeyIsMaskedAndApprovalArgsAreRedacted(t *testing.T) {
	m := initialModel("", false)
	m.width, m.height = 60, 16
	m.screen = screenAPIKey
	m.apiInput.SetValue("super-secret-key")
	m.resize()
	view := m.View().Content
	if strings.Contains(view, "super-secret-key") {
		t.Fatal("API key leaked into the rendered modal")
	}
	for index, line := range strings.Split(view, "\n") {
		if width := lipgloss.Width(line); width > m.width {
			t.Fatalf("API key modal line %d is %d cells wide at width %d", index, width, m.width)
		}
	}
	m.screen = screenApproval
	m.approvalTool = "run_cmd"
	m.approvalArgs = safeApprovalArgs("token=super-secret-key path=workspace")
	if strings.Contains(m.approvalArgs, "super-secret-key") || !strings.Contains(m.approvalArgs, "<redacted>") {
		t.Fatalf("approval arguments were not redacted: %q", m.approvalArgs)
	}
}

func TestModeAndPermissionControlsPreserveComposerAndStayVisibleWhenNarrow(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height, m.screen = 60, 16, screenChat
	m.input.SetValue("keep this draft")
	m.resize()
	view := m.View().Content
	for _, want := range []string{"auto", "Ask before tools", "Enter send"} {
		if !strings.Contains(view, want) {
			t.Fatal(want)
		}
	}
	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}); quit {
		t.Fatal("Ctrl+T unexpectedly quit")
	}
	if m.input.Value() != "keep this draft" {
		t.Fatalf("mode change discarded the composer draft: %q", m.input.Value())
	}
	var command map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &command); err != nil {
		t.Fatalf("mode change did not send valid JSON: %v", err)
	}
	if command["name"] != "mode" || command["args"] != "ask" {
		t.Fatalf("Ctrl+T selected an unexpected mode: %#v", command)
	}
}

func TestTabCyclesInteractionModeWithoutClearingComposer(t *testing.T) {
	for _, test := range []struct {
		name string
		key  tea.KeyPressMsg
		want string
	}{
		{"forward", tea.KeyPressMsg{Code: tea.KeyTab}, "ask"},
		{"backward", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, "agent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := initialModel("", true)
			m.screen = screenChat
			m.input.SetValue("keep this draft")
			var sent bytes.Buffer
			m.bridge.stdin = bufio.NewWriter(&sent)
			if _, quit := m.handleKey(test.key); quit {
				t.Fatal("Tab unexpectedly quit")
			}
			if m.input.Value() != "keep this draft" {
				t.Fatalf("Tab discarded the composer draft: %q", m.input.Value())
			}
			var command map[string]any
			if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &command); err != nil {
				t.Fatalf("Tab did not send valid JSON: %v", err)
			}
			if command["name"] != "mode" || command["args"] != test.want {
				t.Fatalf("Tab selected an unexpected mode: %#v", command)
			}
		})
	}
}

func TestPermissionSelectorSendsSelectedMode(t *testing.T) {
	m := initialModel("", true)
	m.screen, m.permissionIdx = screenPermissions, 2
	var sent bytes.Buffer
	m.bridge.stdin = bufio.NewWriter(&sent)
	if _, quit := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter}); quit {
		t.Fatal("permission selection unexpectedly quit")
	}
	var command map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(sent.Bytes()), &command); err != nil {
		t.Fatalf("permission selection did not send valid JSON: %v", err)
	}
	if command["name"] != "permissions" || command["args"] != "full" {
		t.Fatalf("permission selection sent an unexpected command: %#v", command)
	}
}

func TestStartupUpdateNoticeFitsAndPreservesChat(t *testing.T) {
	for _, size := range [][2]int{{120, 36}, {80, 24}, {40, 16}, {26, 12}} {
		m := initialModel("", true)
		m.width, m.height, m.screen = size[0], size[1], screenChat
		m.resize()
		m.handleBackendEvent(backendEvent{"event": "update_available", "version": "2.0.5"})
		m.syncViewport()
		view := m.View().Content
		if !strings.Contains(view, "/update") || !strings.Contains(view, "available") {
			t.Fatalf("update notice missing at %v: %s", size, view)
		}
		if len(m.messages) != 0 || m.screen != screenChat || m.busy {
			t.Fatal("notice interrupted chat")
		}
		if lipgloss.Height(view) > m.height {
			t.Fatalf("notice overflowed height at %v", size)
		}
		for _, line := range strings.Split(view, "\n") {
			if lipgloss.Width(line) > m.width {
				t.Fatalf("notice overflowed width at %v: %s", size, line)
			}
		}
	}
	matches := commandMatches("/update")
	if len(matches) != 1 || matches[0].name != "update" {
		t.Fatalf("update command missing from palette: %v", matches)
	}
}

func testHistory(m *model, width int) string {
	var rows []string
	for index := range m.messages {
		rows = append(rows, m.messageRows(index, width)...)
	}
	return strings.Join(rows, "\n")
}
