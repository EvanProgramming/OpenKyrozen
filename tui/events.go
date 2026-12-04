package main

import (
	"charm.land/bubbles/v2/textinput"
	"encoding/json"
	"fmt"
	"strings"
)

func stringValue(event map[string]any, key string) string {
	value, _ := event[key].(string)
	return value
}

func stringList(value any) []string {
	items, _ := value.([]any)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

// Close only a still-streaming row. A completed response already owns its row.
func (m *model) finishInterruptedReply(message string) {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].streaming {
			if m.messages[i].text != "" {
				m.messages[i].text += "\n\n"
			}
			m.messages[i].text += message
			m.messages[i].streaming = false
			m.view.invalidate(i)
			return
		}
	}
}

func (m *model) handleBackendEvent(event backendEvent) {
	kind := stringValue(event, "event")
	id := stringValue(event, "request_id")
	// A bound-state snapshot sends navigation and interaction before ready.
	// Deleting an inactive item instead finishes with a response.
	if id != "" && id == m.navigationRequest && (kind == "ready" || kind == "response" || kind == "error") {
		m.navigationRequest = ""
	}
	switch kind {
	case "instruction_source", "instruction_text", "instructions_complete":
		if id != m.instructionRequest || m.utility != "instructions" || m.screen != screenUtility {
			return
		}
		if kind == "instruction_source" {
			if m.instructionText != "" {
				m.instructionText += "\n\n"
			}
			m.instructionText += stringValue(event, "path") + "\n"
		}
		if kind == "instruction_text" {
			m.instructionText += stringValue(event, "text")
		}
		if kind == "instructions_complete" && m.instructionText == "" {
			m.instructionText = "No instruction files apply to this workspace."
		}
		return
	case "update_available":
		m.availableVersion = stringValue(event, "version")
	case "agents_reset", "agent_detail":
		if session := stringValue(event, "session_id"); session != "" && m.activeSessionID != "" && session != m.activeSessionID {
			return
		}
		if scope := stringValue(event, "source_scope_id"); scope != "" && m.activeScopeID != "" && scope != m.activeScopeID {
			return
		}
		if stringValue(event, "event") == "agents_reset" {
			m.agents = nil
		} else {
			for _, agent := range m.agents {
				if stringValue(agent, "run_id") == stringValue(event, "run_id") {
					if reset, _ := event["reset"].(bool); reset {
						agent["detail_text"] = ""
					}
					agent["detail_text"] = stringValue(agent, "detail_text") + stringValue(event, "text")
				}
			}
		}
	case "agents":
		if scope := stringValue(event, "source_scope_id"); scope != "" && m.activeScopeID != "" && scope != m.activeScopeID {
			return
		}
		if session := stringValue(event, "session_id"); session != "" && m.activeSessionID != "" && session != m.activeSessionID {
			return
		}
		m.agents = nil
		if agents, ok := event["agents"].([]any); ok {
			for _, value := range agents {
				if agent, ok := value.(map[string]any); ok {
					m.agents = append(m.agents, agent)
				}
			}
		}
		if detail, ok := event["detail"].(map[string]any); ok {
			m.updateAgent(detail)
		}
		m.agentSelected = minInt(m.agentSelected, maxInt(0, len(m.agents)-1))
	case "subagent":
		if scope := stringValue(event, "source_scope_id"); scope != "" && m.activeScopeID != "" && scope != m.activeScopeID {
			return
		}
		if session := stringValue(event, "session_id"); session != "" && m.activeSessionID != "" && session != m.activeSessionID {
			return
		}
		if agent, ok := event["agent"].(map[string]any); ok {
			m.updateAgent(agent)
			m.agentSelected = minInt(m.agentSelected, maxInt(0, len(m.agents)-1))
		}
	case "runtime_event":
		if id != "" && id == m.activeTurn {
			if runtime, ok := event["runtime_event"].(map[string]any); ok {
				switch stringValue(runtime, "kind") {
				case "turn.failed", "turn.cancelled":
					m.conversation().paused = true
				}
			}
		}
	case "status":
		state := stringValue(event, "state")
		if state == "thinking" && boolValue(event, "busy") && m.activeTurn == "" {
			m.activeTurn = id
		}
		if m.activeTurn != "" && id == m.activeTurn && !boolValue(event, "busy") && (state == "ready" || state == "waiting") {
			m.activeTurn = ""
			m.busy = false
			if state == "waiting" {
				m.conversation().paused = true
				m.finishInterruptedReply(firstNonEmpty(stringValue(event, "message"), "Waiting for setup."))
			}
		}
		m.status = firstNonEmpty(stringValue(event, "message"), state)
		if state == "updating" {
			m.updateInProgress = true
			m.screen = screenUpdating
			m.busy = false
			m.thinkingText = ""
		} else if m.updateInProgress && (state == "ready" || state == "error") {
			m.updateInProgress = false
			if m.screen == screenUpdating {
				m.screen = screenChat
			}
		}
		if state == "thinking" || state == "starting" {
			m.busy = state == "thinking"
		}
		if state == "ready" {
			m.permissionStatus = ""
		}
	case "ready":
		if m.screen == screenCustomProvider {
			m.apiInput.Reset()
			m.apiInput.Prompt = ""
			m.apiInput.Blur()
			m.apiInput.EchoMode = textinput.EchoNormal
			m.screen = screenChat
		}
		if session := stringValue(event, "session_id"); session != "" && session != m.activeSessionID {
			m.agents = nil
			m.agentSelected, m.agentScroll = 0, 0
		}
		m.provider = stringValue(event, "provider")
		m.modelName = stringValue(event, "model")
		m.mainModel = stringValue(event, "main_model")
		m.workspace = stringValue(event, "workspace")
		m.startupBackup = stringValue(event, "backup_path")
		m.selectConversation(m.activeScopeID, stringValue(event, "session_id"))
		m.status = "Ready"
		m.busy = false
		m.backendReady = true
		m.thinkingText = ""
	case "usage":
		m.usageScope = firstNonEmpty(stringValue(event, "scope"), "workspace")
		m.usageAttempts = numberValue(event["attempts"])
		m.usagePromptTokens = numberValue(event["prompt_tokens"])
		m.usageCompletionTokens = numberValue(event["completion_tokens"])
		m.usageReasoningTokens = numberValue(event["reasoning_tokens"])
		m.usageCostPicos = numberValue(event["cost_picos"])
	case "stream_delta":
		m.busy, m.status = true, "Generating…"
		m.thinkingText = ""
		text := stringValue(event, "text")
		for i := len(m.messages) - 1; i >= 0; i-- {
			if m.messages[i].role == "assistant" && m.messages[i].streaming {
				m.view.invalidate(i)
				m.messages[i].text += text
				return
			}
		}
		m.messages = append(m.messages, chatMessage{role: "assistant", text: text, streaming: true})
	case "thinking":
		m.thinkingText = firstNonEmpty(stringValue(event, "text"), "Working…")
		m.busy = true
		m.status = "Thinking…"
	case "response":
		text := stringValue(event, "text")
		if m.activeTurn != "" && id != m.activeTurn && !m.updateInProgress {
			m.messages = append(m.messages, chatMessage{role: "assistant", text: text})
			return
		}
		if m.updateInProgress {
			m.updateInProgress = false
			m.errorText = firstNonEmpty(text, "The update did not complete.")
			m.status = "Update failed"
			m.screen = screenError
			m.busy = false
			m.thinkingText = ""
			return
		}
		m.input.Placeholder = "Ask Kyrozen anything…"
		for i := len(m.messages) - 1; i >= 0; i-- {
			if m.messages[i].role == "assistant" && m.messages[i].streaming && (m.activeTurn == "" || m.activeTurn == id) {
				m.view.invalidate(i)
				m.messages[i].text, m.messages[i].streaming = text, false
				m.messages[i].rendered = ""
				m.messages[i].renderedWidth = 0
				m.busy = false
				m.thinkingText = ""
				return
			}
		}
		m.messages = append(m.messages, chatMessage{role: "assistant", text: text})
		m.busy = false
		m.thinkingText = ""
	case "restart":
		m.status = "Restarting…"
		m.busy = false
		m.thinkingText = ""
		m.restart = true
	case "tool_receipt":
		if receipt, ok := event["receipt"].(map[string]any); ok {
			m.messages = append(m.messages, chatMessage{
				role: "receipt", status: receiptStatus(receipt),
				text: receiptSummary(receipt), toolAction: stringValue(receipt, "action"),
				toolDetail: safeToolDetail(stringValue(receipt, "result")),
			})
		}
	case "tasks":
		previous := make(map[string]string, len(m.tasks))
		for _, task := range m.tasks {
			previous[task.id] = task.status
		}
		m.tasks = parseTasks(event["tasks"])
		m.workingPlan = parseWorkingPlan(event["working_plan"])
		if !m.reducedMotion {
			for _, task := range m.tasks {
				if previous[task.id] == "running" && task.status == "succeeded" {
					m.taskFlashID, m.taskFlashTick = task.id, 8
					break
				}
			}
		}
	case "working_plan":
		if sessionID := stringValue(event, "session_id"); sessionID != "" && m.activeSessionID != "" && sessionID != m.activeSessionID {
			return
		}
		incoming := parseWorkingPlan(event["working_plan"])
		if m.workingPlan != nil && incoming != nil && incoming.updatedAt < m.workingPlan.updatedAt {
			return
		}
		m.workingPlan = incoming
	case "task_update":
		if sessionID := stringValue(event, "session_id"); sessionID != "" && m.activeSessionID != "" && sessionID != m.activeSessionID {
			return
		}
		taskID, status := stringValue(event, "task_id"), stringValue(event, "status")
		for index := range m.tasks {
			if m.tasks[index].id == taskID && status != "" {
				m.tasks[index].status = status
			}
		}
		if m.workingPlan != nil {
			for index := range m.workingPlan.tasks {
				if m.workingPlan.tasks[index].id == taskID {
					if status != "" {
						m.workingPlan.tasks[index].status = status
					}
					if reason := stringValue(event, "reason"); reason != "" {
						m.workingPlan.tasks[index].reason = reason
					}
				}
			}
		}
	case "navigation":
		m.applyNavigation(event)
	case "interaction":
		if value, ok := event["interaction"].(map[string]any); ok {
			m.applyInteraction(value)
		}
	case "permission_check":
		m.permissionStatus = stringValue(event, "state")
	case "graph_state":
		m.graph = parseGraph(event["graph"])
		m.graphSelected = minInt(m.graphSelected, maxInt(0, len(m.graph.miniNodes)-1))
	case "github_state":
		if value, ok := event["github"].(map[string]any); ok {
			m.messages = append(m.messages, chatMessage{role: "assistant", text: firstNonEmpty(stringValue(value, "message"), "GitHub CLI status unavailable.")})
		}
	case "onboarding_complete":
		m.completeOnboarding()
	case "prompt":
		m.handlePrompt(event)
	case "approval_detail":
		if stringValue(event, "request_id") != m.approvalID {
			break
		}
		m.approvalArgs = safeApprovalArgs(m.approvalArgs + stringValue(event, "text"))
		m.setApprovalContent()
	case "approval_detail_complete":
		if stringValue(event, "request_id") == m.approvalID {
			m.approvalDetailsComplete = true
		}
	case "error":
		if id == m.activeTurn || m.activeTurn == "" {
			m.conversation().paused = true
		}
		if id != "" && id == m.activeTurn {
			m.finishInterruptedReply("Turn failed · " + firstNonEmpty(stringValue(event, "error"), "Backend error"))
			// A submit rejected before the worker starts has no final idle event.
			if stringValue(event, "code") == "busy" {
				m.activeTurn = ""
			}
		}
		if m.onboardingKind != "" {
			switch stringValue(event, "code") {
			case "model_setup_failed":
				m.recoveryScreen = screenModel
			case "provider_setup_failed", "invalid_provider":
				m.recoveryScreen = screenProvider
			case "api_key_setup_failed", "empty_api_key":
				m.recoveryScreen = screenAPIKey
			case "invalid_permissions":
				m.recoveryScreen = screenPermissions
			}
		}
		m.setError(firstNonEmpty(stringValue(event, "error"), "Backend error"))
	case "exit":
		m.status, m.busy = "Stopped", false
		m.thinkingText = ""
	}
}

func (m *model) reduceBackendLine(line backendLineMsg) {
	if line.err != nil {
		m.setError(line.err.Error())
		return
	}
	m.handleBackendEvent(line.event)
}

func (m *model) applyInteraction(value map[string]any) {
	m.interactionMode = firstNonEmpty(stringValue(value, "preference_mode"), "auto")
	m.fastBackend = firstNonEmpty(stringValue(value, "system_one_backend"), stringValue(value, "fast_backend"), "off")
	if assist, ok := value["decision_assist"].(map[string]any); ok {
		m.decisionAssistBackend = firstNonEmpty(stringValue(assist, "backend"), "off")
		m.decisionAssistConsent = boolValue(assist, "kev_private_consent")
		m.jeVConfigured = boolValue(assist, "jev_configured")
		m.systemOneModel = firstNonEmpty(stringValue(assist, "jev_model_alias"), "jev-latest")
		m.systemOneRelease = firstNonEmpty(stringValue(assist, "jev_model_release_date"), "release unknown")
		m.systemOneHealth = firstNonEmpty(stringValue(assist, "jev_health"), "unknown")
		currentBackend := firstNonEmpty(stringValue(value, "system_one_backend"), stringValue(value, "fast_backend"), "off")
		if calibration, ok := assist["calibration"].(map[string]any); ok {
			validated := false
			if backends, ok := calibration["backends"].(map[string]any); ok {
				if policies, ok := backends[currentBackend].(map[string]any); ok {
					for _, rawPolicy := range policies {
						if policy, ok := rawPolicy.(map[string]any); ok && boolValue(policy, "validated") {
							validated = true
						}
					}
				}
			}
			if validated {
				m.systemOneCalibration = "available"
			} else {
				m.systemOneCalibration = "not calibrated"
			}
		}
	}
	m.permissionMode = firstNonEmpty(stringValue(value, "permission_mode"), "ask")
	m.jeVConfigured = boolValue(value, "permission_jev_configured")
	m.effectiveMode = firstNonEmpty(stringValue(value, "effective_mode"), m.interactionMode)
	if raw, ok := value["pending_question"].(map[string]any); ok {
		request := &questionRequest{requestID: stringValue(raw, "request_id")}
		if questions, ok := raw["questions"].([]any); ok {
			for _, value := range questions {
				item, ok := value.(map[string]any)
				if !ok {
					continue
				}
				question := interactionQuestion{id: stringValue(item, "id"), header: stringValue(item, "header"), prompt: stringValue(item, "prompt")}
				if choices, ok := item["choices"].([]any); ok {
					for _, value := range choices {
						choice, ok := value.(map[string]any)
						if !ok {
							continue
						}
						question.choices = append(question.choices, interactionChoice{id: stringValue(choice, "id"), label: stringValue(choice, "label"), description: stringValue(choice, "description")})
					}
				}
				request.questions = append(request.questions, question)
			}
		}
		m.pendingQuestion, m.questionIdx, m.choiceIdx = request, 0, 0
		m.questionAnswers = make(map[string]any)
		if len(request.questions) > 0 {
			m.screen = screenQuestion
			m.startTransition()
		}
	} else {
		m.pendingQuestion = nil
		if m.screen == screenQuestion {
			m.screen = screenChat
		}
	}
	if raw, ok := value["pending_plan"].(map[string]any); ok {
		plan := &planProposal{planID: stringValue(raw, "plan_id"), fingerprint: stringValue(raw, "fingerprint"),
			title: stringValue(raw, "title"), summary: stringValue(raw, "summary")}
		if version, ok := raw["version"].(float64); ok {
			plan.version = int(version)
		}
		if version, ok := raw["version"].(int); ok {
			plan.version = version
		}
		if steps, ok := raw["steps"].([]any); ok {
			for _, value := range steps {
				item, ok := value.(map[string]any)
				if !ok {
					continue
				}
				step := planStep{id: stringValue(item, "id"), title: stringValue(item, "title"), description: stringValue(item, "description")}
				if acceptance, ok := item["acceptance"].([]any); ok {
					for _, criterion := range acceptance {
						step.acceptance = append(step.acceptance, fmt.Sprint(criterion))
					}
				}
				plan.steps = append(plan.steps, step)
			}
		}
		if m.pendingPlan == nil || m.pendingPlan.planID != plan.planID || m.pendingPlan.version != plan.version {
			m.planScroll = 0
		}
		m.pendingPlan = plan
		if m.pendingQuestion == nil {
			m.screen = screenPlan
			m.startTransition()
		}
	} else {
		m.pendingPlan = nil
		m.planScroll = 0
		if m.screen == screenPlan {
			m.screen = screenChat
		}
	}
}

func parseTasks(value any) []taskItem {
	items, _ := value.([]any)
	tasks := make([]taskItem, 0, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		tasks = append(tasks, taskItem{
			id: stringValue(item, "id"), description: stringValue(item, "description"),
			status: stringValue(item, "status"), reason: stringValue(item, "reason"),
			supersedes: stringList(item["supersedes"]), supersededBy: stringList(item["superseded_by"]),
		})
	}
	return tasks
}

func parseWorkingPlan(value any) *workingPlanView {
	if value == nil {
		return nil
	}
	item, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	return &workingPlanView{
		planID: stringValue(item, "plan_id"), revision: numberValue(item["revision"]),
		status: stringValue(item, "status"), reason: stringValue(item, "reason"),
		updatedAt: stringValue(item, "updated_at"),
		tasks:     parseTasks(item["tasks"]),
	}
}

func (m *model) applyNavigation(event backendEvent) {
	changed := stringValue(event, "active_session_id") != m.activeSessionID || stringValue(event, "active_scope_id") != m.activeScopeID
	if changed {
		m.agents = nil
		m.agentSelected, m.agentScroll = 0, 0
		m.workingPlan = nil
	}
	m.selectConversation(stringValue(event, "active_scope_id"), stringValue(event, "active_session_id"))
	m.workspace = firstNonEmpty(stringValue(event, "workspace"), m.workspace)
	m.navigation = nil
	if groups, ok := event["groups"].([]any); ok {
		for _, raw := range groups {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			group := navigationGroup{scope: stringValue(item, "scope"), scopeID: stringValue(item, "scope_id"), name: stringValue(item, "name"), path: stringValue(item, "path")}
			if chats, ok := item["chats"].([]any); ok {
				for _, rawChat := range chats {
					if chat, ok := rawChat.(map[string]any); ok {
						group.chats = append(group.chats, navigationChat{id: stringValue(chat, "session_id"), title: stringValue(chat, "title"), updatedAt: stringValue(chat, "updated_at")})
					}
				}
			}
			m.navigation = append(m.navigation, group)
		}
	}
	m.navigationIndex = 0
	for index, target := range m.navigationTargets() {
		if target.kind == "chat" && target.scopeID == m.activeScopeID && target.id == m.activeSessionID {
			m.navigationIndex = index
			break
		}
	}
	if !changed && !boolValue(event, "replace_messages") && len(m.messages) > 0 {
		return
	}
	m.view.reset()
	m.messages = nil
	if messages, ok := event["messages"].([]any); ok {
		for _, raw := range messages {
			if item, ok := raw.(map[string]any); ok {
				m.messages = append(m.messages, chatMessage{role: stringValue(item, "role"), text: stringValue(item, "text")})
			}
		}
	}
	m.syncViewport()
}

func (m *model) handlePrompt(event backendEvent) {
	switch stringValue(event, "kind") {
	case "onboarding":
		m.onboardingKind = firstNonEmpty(stringValue(event, "onboarding"), m.onboardingKind)
		m.onboardingPreviousVersion = stringValue(event, "previous_version")
		m.onboardingWaiting = false
		m.screen = screenOnboarding
		m.startTransition()
	case "api_key":
		m.apiInput.EchoMode = textinput.EchoPassword
		m.apiInput.EchoCharacter = '•'
		m.fastKeyInput = false
		m.permissionKeyInput = false
		m.onboardingWaiting = false
		m.screen = screenAPIKey
		m.startTransition()
		m.apiInput.Reset()
		m.apiInput.Prompt = ""
		m.apiInput.Placeholder = firstNonEmpty(stringValue(event, "message"), "Enter API key")
		m.apiInput.Focus()
	case "custom_provider":
		m.apiInput.Reset()
		m.apiInput.Prompt = stringValue(event, "message")
		m.apiInput.EchoMode = textinput.EchoNormal
		if boolValue(event, "secret") {
			m.apiInput.EchoMode = textinput.EchoPassword
			m.apiInput.EchoCharacter = '•'
		}
		m.apiInput.Placeholder = stringValue(event, "current")
		m.apiInput.Focus()
		m.screen = screenCustomProvider
		m.startTransition()
	case "fast_key":
		m.apiInput.EchoMode = textinput.EchoPassword
		m.apiInput.EchoCharacter = '•'
		m.fastKeyInput = true
		m.decisionAssistKeyInput = false
		m.permissionKeyInput = false
		m.screen = screenAPIKey
		m.apiInput.Reset()
		m.apiInput.Placeholder = "Enter Jev API key for System One (paid TypeSafe calls)"
		m.apiInput.Focus()
	case "decision_assist_key":
		m.apiInput.EchoMode = textinput.EchoPassword
		m.apiInput.EchoCharacter = '•'
		m.fastKeyInput = false
		m.decisionAssistKeyInput = true
		m.permissionKeyInput = false
		m.screen = screenAPIKey
		m.apiInput.Reset()
		m.apiInput.Placeholder = "Enter Jev API key (paid TypeSafe calls)"
		m.apiInput.Focus()
	case "permission_jev_key":
		m.apiInput.EchoMode = textinput.EchoPassword
		m.apiInput.EchoCharacter = '•'
		m.fastKeyInput = false
		m.decisionAssistKeyInput = false
		m.permissionKeyInput = true
		m.screen = screenAPIKey
		m.apiInput.Reset()
		m.apiInput.Placeholder = firstNonEmpty(stringValue(event, "message"), "Enter Jev API key for protected full access")
		m.apiInput.Focus()
	case "provider":
		m.pickerFilter = ""
		m.pickerSearching = false
		m.onboardingWaiting = false
		m.providerList = nil
		if providers, ok := event["providers"].([]any); ok {
			for _, raw := range providers {
				if item, ok := raw.(map[string]any); ok {
					m.providerList = append(m.providerList, stringValue(item, "name"))
				}
			}
		}
		m.providerIdx, m.screen = 0, screenProvider
		for i, name := range m.providerList {
			if name == stringValue(event, "current") {
				m.providerIdx = i
				break
			}
		}
	case "permissions":
		m.openPermissions(stringValue(event, "selected"))
		m.startTransition()
	case "model":
		m.modelChoices = stringList(event["choices"])
		m.modelPromptReturn = m.screen
		m.modelPromptMessage = stringValue(event, "message")
		m.apiInput.EchoMode = textinput.EchoNormal
		m.apiInput.Reset()
		m.apiInput.Placeholder = "Model name or auto"
		m.apiInput.SetValue(firstNonEmpty(stringValue(event, "current"), "auto"))
		m.apiInput.Focus()
		m.screen = screenModel
		m.startTransition()
	case "approval":
		m.approvalID = stringValue(event, "request_id")
		m.approvalTool = stringValue(event, "action")
		m.approvalArgs = stringValue(event, "args")
		m.approvalDetailsComplete = true
		if complete, ok := event["details_complete"].(bool); ok {
			m.approvalDetailsComplete = complete
		}
		if chunks, ok := event["args_chunks"].([]any); ok {
			var joined strings.Builder
			for _, chunk := range chunks {
				if text, ok := chunk.(string); ok {
					joined.WriteString(text)
				}
			}
			m.approvalArgs = joined.String()
		}
		if operation, ok := event["operation"]; ok && operation != nil {
			if encoded, err := json.MarshalIndent(operation, "", "  "); err == nil {
				m.approvalArgs = string(encoded)
			}
		}
		m.approvalArgs = safeApprovalArgs(m.approvalArgs)
		m.setApprovalContent()
		m.approvalView.GotoTop()
		m.screen = screenApproval
		m.startTransition()
	case "self_learning":
		m.onboardingSelfLearning = boolValue(event, "onboarding")
		m.onboardingWaiting = false
		m.features = nil
		if features, ok := event["features"].([]any); ok {
			for _, raw := range features {
				if item, ok := raw.(map[string]any); ok {
					m.features = append(m.features, featureItem{name: stringValue(item, "name"), enabled: boolValue(item, "enabled"), description: stringValue(item, "description"), status: stringValue(item, "status"), productStatus: stringValue(item, "product_status")})
				}
			}
		}
		if runtime, ok := event["runtime"].(map[string]any); ok {
			m.learningMode = stringValue(runtime, "mode")
			m.learningStatus = stringValue(runtime, "status")
			m.learningModel = stringValue(runtime, "model")
			m.learningDetail = stringValue(runtime, "detail")
		}
		m.learningCostSource = stringValue(event, "cost_source")
		m.featureIdx, m.screen = 0, screenSelfLearning
		m.startTransition()
	case "mode":
		modes := []string{"auto", "ask", "plan", "agent"}
		m.modeIdx = 0
		selected := stringValue(event, "selected")
		for index, mode := range modes {
			if mode == selected {
				m.modeIdx = index
			}
		}
		m.screen = screenMode
		m.startTransition()
	case "graph":
		m.screen = screenGraph
		m.startTransition()
	case "agents":
		m.screen = screenAgents
		m.agentScroll = 0
	case "github_auth":
		m.githubBinary = stringValue(event, "binary")
		m.githubHostname = firstNonEmpty(stringValue(event, "hostname"), "github.com")
		m.screen = screenGithubAuth
		m.startTransition()
	case "project":
		m.screen = screenProject
		m.projectInput.Reset()
		m.projectInput.Focus()
		m.startTransition()
	case "sessions":
		m.navigationOpen, m.navigationFocused = true, true
		m.input.Blur()
	}
}

func (m *model) completeOnboarding() {
	settings := loadUISettings()
	settings.LastSeenVersion = version
	settings.OnboardingComplete = true
	if err := saveUISettings(settings); err != nil {
		m.setError("Could not save onboarding state: " + err.Error())
		return
	}
	m.onboardingKind = ""
	m.onboardingPreviousVersion = ""
	m.onboardingWaiting = false
	m.onboardingSelfLearning = false
	m.screen = screenChat
	m.status = "Ready"
}

func (m *model) startTransition() {
	if !m.reducedMotion {
		m.transitionTick = 4
	}
}

func safeApprovalArgs(value string) string {
	return uiSensitiveArgRE.ReplaceAllString(value, "$1=<redacted>")
}

func safeToolDetail(value string) string {
	return strings.TrimSpace(uiSensitiveArgRE.ReplaceAllString(value, "$1=<redacted>"))
}

func receiptStatus(receipt map[string]any) string {
	if success, ok := receipt["success"].(bool); ok && success {
		return "success"
	}
	failure := strings.ToLower(stringValue(receipt, "failure"))
	if strings.Contains(failure, "denied") || strings.Contains(failure, "blocked") {
		return "blocked"
	}
	return "failure"
}

func boolValue(values map[string]any, key string) bool {
	value, _ := values[key].(bool)
	return value
}
