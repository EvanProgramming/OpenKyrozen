package main

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTranscriptScrollFrameTime(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 120, 30
	for i := 0; i < 1000; i++ {
		m.messages = append(m.messages, chatMessage{role: "user", text: fmt.Sprintf("Review export %d", i)},
			chatMessage{role: "assistant", text: "I reviewed **export.go** and the integration test. Both use the same schema."})
	}
	m.resize()
	var frames []time.Duration
	for i := 0; i < 120; i++ {
		started := time.Now()
		updated, _ := m.Update(tea.MouseWheelMsg{Y: 2, Button: tea.MouseWheelUp})
		m = updated.(model)
		_ = m.View().Content
		frames = append(frames, time.Since(started))
	}
	sort.Slice(frames, func(i, j int) bool { return frames[i] < frames[j] })
	p95 := frames[len(frames)*95/100]
	t.Logf("120×30, 1000 user/assistant turns, 120 wheel updates + frame renders, p95 %v", p95)
	if p95 > 16*time.Millisecond {
		t.Fatalf("scroll frame p95 exceeds 16ms: %v", p95)
	}
}
func TestResizeKeepsReadPositionInsideMessage(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 64, 14
	var words []string
	for i := 0; i < 400; i++ {
		words = append(words, fmt.Sprintf("word%03d", i))
	}
	m.messages = []chatMessage{{role: "user", text: "hello"}, {role: "user", text: strings.Join(words, " ")}}
	m.resize()
	m.followTail = false
	m.view.SetYOffset(17)
	before := strings.Fields(ansi.Strip(strings.Split(m.view.View(), "\n")[0]))[0]
	m.width = 97
	m.resize()
	if top := ansi.Strip(strings.Split(m.view.View(), "\n")[0]); !strings.Contains(top, before) {
		t.Fatalf("anchor %q missing from first row %q", before, top)
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "Latest") {
		t.Fatal("missing jump to latest")
	}
}
func TestComposerGrowsAndReturnsSpace(t *testing.T) {
	m := initialModel("", true)
	m.width, m.height = 80, 24
	m.resize()
	base := m.historyHeight()
	for n := 2; n <= 8; n++ {
		m.input.SetValue(strings.Repeat("abc\n", n-1) + "last")
		m.syncViewport()
		if got, want := m.input.Height(), minInt(n, 5); got != want {
			t.Fatalf("%d lines: got %d rows, want %d", n, got, want)
		}
	}
	m.input.Reset()
	m.syncViewport()
	if m.input.Height() != 1 || m.historyHeight() != base {
		t.Fatal("clearing draft did not restore viewport space")
	}
}

func TestShortDecisionSheetsKeepSelectionAndActions(t *testing.T) {
	for _, size := range [][2]int{{32, 8}, {40, 12}, {60, 16}, {80, 24}} {
		m := initialModel("", true)
		m.width, m.height = size[0], size[1]
		m.onboardingKind = "new"
		m.pendingQuestion = &questionRequest{questions: []interactionQuestion{{header: "Scope", prompt: "What should I change?", choices: []interactionChoice{{label: "One file"}, {label: "Both files"}}}}}
		m.choiceIdx = 3
		m.permissionIdx = 2
		m.pendingPlan = &planProposal{title: "Export", version: 1, summary: strings.Repeat("Summary ", 15), steps: []planStep{{title: "One"}}}
		m.pendingDeleteKind = "delete_chat"
		m.pendingDeleteTitle = "Session 7"
		m.apiInput.SetValue("private-test-key")
		m.approvalTool = "write_file"
		m.approvalArgs = strings.Repeat("long args ", 120)
		m.modelPromptMessage = strings.Repeat("Provider feedback ", 30)
		m.resize()
		for _, spec := range []struct {
			screen   screen
			required []string
		}{
			{screenPermissions, []string{"Permissions", "Full access without Jev", "Enter", "Esc"}},
			{screenQuestion, []string{"Question", "Skip", "Enter", "Esc"}},
			{screenAPIKey, []string{"API key", "•", "Enter", "Esc"}},
			{screenModel, []string{"Main model", "Enter", "Esc"}},
			{screenApproval, []string{"Approval required", "write_file", "approve", "deny"}},
			{screenError, []string{"Error", "Esc back"}},
			{screenPlan, []string{"Export", "accept", "revise", "cancel"}},
			{screenDeleteConfirm, []string{"Session 7", "delete", "cancel"}},
		} {
			m.screen = spec.screen
			frame := ansi.Strip(m.View().Content)
			for _, want := range spec.required {
				if !strings.Contains(frame, want) {
					t.Fatalf("%v %s clipped %q:\n%s", size, m.screen, want, frame)
				}
			}
		}
	}
}
