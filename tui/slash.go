package main

import (
	"strings"
	"unicode"
)

type command struct {
	name        string
	aliases     []string
	description string
}

var commands = []command{
	{name: "help", description: "Read keyboard shortcuts and command instructions"},
	{name: "instructions", description: "Read instructions applied to this workspace"},
	{name: "queue", description: "Edit, withdraw or resume queued follow-ups"},
	{name: "latest", description: "Jump to the newest message"},
	{name: "usage", description: "Inspect token usage and cost"},
	{name: "mode", aliases: nil, description: "Switch auto, ask, plan, or agent interaction mode"},
	{name: "ask", aliases: nil, description: "Use read-only Ask mode"},
	{name: "plan", aliases: nil, description: "Use Plan mode or accept/cancel a plan"},
	{name: "question", aliases: nil, description: "Reopen, skip, or cancel clarification"},
	{name: "agent", aliases: nil, description: "Switch auto, coder, or researcher mode"},
	{name: "permissions", aliases: []string{"permission"}, description: "Choose Ask, protected full access, or full access"},
	{name: "agents", description: "Inspect parallel agents, results, and independent reviews"},
	{name: "cancel", aliases: nil, description: "Cancel the active foreground turn"},
	{name: "new", aliases: nil, description: "Start a new chat in the current project"},
	{name: "project", aliases: nil, description: "Create or open a directory as a new project chat"},
	{name: "sessions", aliases: nil, description: "Show project and chat navigation"},
	{name: "session", aliases: nil, description: "Switch chat: /session <id>"},
	{name: "system-one", aliases: nil, description: "Switch System One off, Jev API, or local Kev-0.8B (less accurate)"},
	{name: "fast", aliases: nil, description: "Legacy alias for /system-one"},
	{name: "decision-assist", aliases: []string{"assist"}, description: "Enable Jev/Kev checks for learning, memory, and tool output"},
	{name: "attach", aliases: nil, description: "Stage files; drop paths after /attach"},
	{name: "graph", aliases: nil, description: "Open, inspect, or refresh the project graph"},
	{name: "github", aliases: []string{"gh"}, description: "Check or authenticate GitHub CLI"},
	{name: "skills", aliases: nil, description: "Show built-in and installed skill versions"},
	{name: "ponytail", aliases: nil, description: "Set coding simplicity level"},
	{name: "provider", aliases: []string{"p"}, description: "Choose or configure an LLM provider"},
	{name: "custom-provider", aliases: nil, description: "Create, edit, select, or remove a custom OpenAI-compatible profile"},
	{name: "api_key", aliases: []string{"key"}, description: "Set a provider API key"},
	{name: "learn", aliases: []string{"index"}, description: "Re-index the active workspace"},
	{name: "tasks", aliases: []string{"task"}, description: "Show durable task progress"},
	{name: "history", aliases: nil, description: "Show the numbered conversation history tree"},
	{name: "rollback", aliases: nil, description: "Preview a node, then restore it: /rollback <number> confirm"},
	{name: "self-learning", aliases: []string{"learning-settings"}, description: "Tune self-learning features"},
	{name: "learning", aliases: nil, description: "Inspect learning proposals and evidence"},
	{name: "memory", aliases: nil, description: "Explain or forget a memory claim"},
	{name: "forget", aliases: nil, description: "Review recent learnings"},
	{name: "settings", aliases: nil, description: "Configure display, interaction mode, System One, and Decision Assist"},
	{name: "update", aliases: nil, description: "Update the installed agent"},
	{name: "model", aliases: nil, description: "Pin one main model or restore automatic selection"},
	{name: "quit", aliases: []string{"exit"}, description: "Close OpenKyrozen"},
}

// commandMatches deliberately only considers the first non-space character.
// A slash in prose, a URL, a path, or a code block therefore remains ordinary
// text and never steals the user's arrow keys.
func commandMatches(value string) []command {
	trimmed := strings.TrimLeftFunc(value, unicode.IsSpace)
	if !strings.HasPrefix(trimmed, "/") {
		return nil
	}
	body := strings.TrimPrefix(trimmed, "/")
	token := body
	if fields := strings.Fields(body); len(fields) > 0 {
		token = fields[0]
	}
	token = strings.ToLower(token)
	for _, item := range commands {
		if item.name == token {
			return []command{item}
		}
		for _, alias := range item.aliases {
			if alias == token {
				return []command{item}
			}
		}
	}
	var matches []command
	for _, item := range commands {
		if strings.HasPrefix(item.name, token) {
			matches = append(matches, item)
			continue
		}
		for _, alias := range item.aliases {
			if strings.HasPrefix(alias, token) {
				matches = append(matches, item)
				break
			}
		}
	}
	return matches
}

func commandToken(value string) (start, end int, token string, ok bool) {
	start = len(value) - len(strings.TrimLeftFunc(value, unicode.IsSpace))
	if start >= len(value) || value[start] != '/' {
		return 0, 0, "", false
	}
	rest := value[start+1:]
	end = start + 1 + len(rest)
	if space := strings.IndexFunc(rest, unicode.IsSpace); space >= 0 {
		end = start + 1 + space
	}
	return start, end, strings.ToLower(value[start+1 : end]), true
}

func replaceCommand(value string, item command) string {
	start, end, _, ok := commandToken(value)
	if !ok {
		return value
	}
	return value[:start] + "/" + item.name + value[end:]
}
