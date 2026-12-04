package main

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"strings"
)

func (m model) settingsRow(index int, label, value string) string {
	cursor, labelStyle := mutedStyle.Render("·"), softStyle
	if index == m.settingsIdx {
		cursor, labelStyle = brandStyle.Render("›"), titleStyle
	}
	return cursor + " " + labelStyle.Render(label) + "  " + mutedStyle.Render(value)
}

func (m model) modal(background string) string {
	modalWidth := maxInt(1, m.width-2)
	var body string
	switch m.screen {
	case screenProvider:
		lines := []string{m.setupTitle("Providers", 1), titleStyle.Render("Choose a provider"), m.pickerPrompt(), ""}
		indices := m.providerIndices()
		limit := maxInt(1, m.height-8)
		start := 0
		for i, id := range indices {
			if id == m.providerIdx {
				start = maxInt(0, i-limit+1)
				break
			}
		}
		for _, id := range indices[start:minInt(len(indices), start+limit)] {
			marker, style := "  ", softStyle
			if id == m.providerIdx {
				marker, style = "› ", brandStyle
			}
			lines = append(lines, style.Render(marker+m.providerList[id]))
		}
		if len(indices) == 0 {
			lines = append(lines, "No matching providers")
		}
		hint := "↑↓ select   Enter choose   Ctrl+F search   Esc back"
		if m.width < 52 {
			hint = "Enter choose · Esc back"
		}
		return detailPage(lines, hint, m.width, m.height)
	case screenOnboarding:
		if m.onboardingKind == "update" {
			previous := firstNonEmpty(m.onboardingPreviousVersion, "an earlier release")
			body = strings.Join([]string{
				brandStyle.Render("OpenKyrozen update"),
				titleStyle.Render("Your setup is already here"),
				softStyle.Render(fmt.Sprintf("Updated from %s to %s.", previous, version)),
				mutedStyle.Render("Your provider, workspace, memory, and settings stay in place."),
				"",
				greenStyle.Render("Enter  continue"),
				mutedStyle.Render("Ctrl+C  quit"),
			}, "\n")
		} else {
			prompt := "Enter to choose a provider"
			if m.onboardingWaiting {
				prompt = "Waiting for setup…"
			}
			body = brandStyle.Render("OpenKyrozen setup") + "\n" + mutedStyle.Render(prompt)
		}
	case screenAPIKey:
		field := m.apiInput
		field.Placeholder = "API key"
		body = m.formBody(m.setupTitle("API key", 1), firstNonEmpty(m.apiInput.Placeholder, "Enter your API key. It is stored encrypted locally."), field.View(), "Enter confirm · Esc cancel")
	case screenModel:
		body = m.formBody(m.setupTitle("Main model", 2), firstNonEmpty(m.modelPromptMessage, "Enter a model tag or auto."), m.apiInput.View(), "Enter save · Esc cancel")
	case screenCustomProvider:
		field := m.apiInput
		field.Prompt = ""
		body = m.formBody(m.setupTitle("Custom provider", 1), m.apiInput.Prompt, field.View(), "Enter continue · Esc cancel")
	case screenProject:
		body = m.formBody(brandStyle.Render("New project"), "Enter a project directory. OpenKyrozen creates it if needed.", m.projectInput.View(), "Enter open · Esc cancel")
	case screenDeleteConfirm:
		title, consequence := "Delete conversation", "Saved conversation data and history snapshots will be removed."
		if m.pendingDeleteKind == "delete_project" {
			title = "Delete project"
			consequence = m.pendingDeletePath + "\nThe project folder moves to system trash. Project chats and data will be removed."
		}
		if m.pendingDeleteKind == "delete_project" && m.pendingDeletePath == "" {
			consequence = strings.TrimSpace(consequence)
		}
		message := limitRows(ansiWrap(consequence, maxInt(1, m.width-2)), maxInt(1, m.height-6))
		actions := redStyle.Render("Y delete") + "   " + softStyle.Render("N / Esc cancel")
		if m.pendingDeleteKind == "delete_project" {
			actions = redStyle.Render("Y trash") + "   " + softStyle.Render("N / Esc cancel")
		}
		body = strings.Join([]string{redStyle.Render(title), titleStyle.Render(m.pendingDeleteTitle), mutedStyle.Render(message), actions}, "\n")
	case screenApproval:
		body = m.approvalBody()
	case screenSelfLearning:
		if m.onboardingSelfLearning {
			localCursor, localStyle := mutedStyle.Render("·"), softStyle
			remoteCursor, remoteStyle := mutedStyle.Render("·"), softStyle
			if m.featureIdx == 0 {
				localCursor, localStyle = brandStyle.Render("›"), titleStyle
			} else {
				remoteCursor, remoteStyle = brandStyle.Render("›"), titleStyle
			}
			body = strings.Join([]string{
				brandStyle.Render("Memory"),
				titleStyle.Render("Choose self-learning"),
				mutedStyle.Render("Pick how Kyrozen should learn during setup."),
				"",
				mutedStyle.Render("↑↓ select  Enter continue  L/R choose directly  Esc cancel"),
				localCursor + " " + localStyle.Render("L  Local Qwen2.5"),
				softStyle.Render("   Private, CPU/RAM/disk only; no API cost."),
				remoteCursor + " " + remoteStyle.Render("R  Remote provider-backed"),
				softStyle.Render("   Uses your configured provider and API key."),
				"",
				greenStyle.Render("Choose one to finish setup."),
			}, "\n")
			break
		}
		runtime := firstNonEmpty(m.learningMode, "setup_required") + " / " + firstNonEmpty(m.learningStatus, "setup_required")
		if m.learningModel != "" {
			runtime += " / " + m.learningModel
		}
		hint := "L local free Qwen2.5  ·  R remote API  ·  ↑↓ select  Space toggle  Esc close"
		if m.onboardingSelfLearning {
			hint = "L local free Qwen2.5  ·  R remote provider-backed learning  ·  choose one to finish setup"
		}
		lines := []string{brandStyle.Render("Memory"), titleStyle.Render("Self-learning settings"), mutedStyle.Render(runtime), mutedStyle.Render(m.learningDetail), mutedStyle.Render(m.learningCostSource), mutedStyle.Render(hint), ""}
		for index, item := range m.features {
			cursor, style := mutedStyle.Render("·"), softStyle
			rowStyle := lipgloss.NewStyle().Padding(0, 1)
			if index == m.featureIdx {
				cursor, style = brandStyle.Render("›"), titleStyle
				rowStyle = rowStyle.Background(lipgloss.Color(surfaceHi))
			}
			check := "○"
			if item.enabled {
				check = "●"
			}
			state := firstNonEmpty(item.status, "never") + " · " + firstNonEmpty(item.productStatus, "none")
			lines = append(lines, rowStyle.Render(cursor+" "+style.Render(check+" "+item.name)), mutedStyle.Render("    "+item.description+" · "+state))
		}
		body = strings.Join(lines, "\n")
	case screenSettings:
		usageScope := firstNonEmpty(m.usageScope, "workspace")
		learning := firstNonEmpty(m.learningMode, "not configured") + " · " + firstNonEmpty(m.learningStatus, "waiting")
		toolDetails := "HIDDEN"
		if m.showToolDetails {
			toolDetails = "VISIBLE"
		}
		consent := "OFF"
		if m.decisionAssistConsent {
			consent = "ON"
		}
		rows := []string{toolDetails, strings.ToUpper(firstNonEmpty(m.interactionMode, "auto")), strings.ToUpper(firstNonEmpty(m.fastBackend, "off")), strings.ToUpper(firstNonEmpty(m.decisionAssistBackend, "off")), consent, firstNonEmpty(m.mainModel, "AUTO (simple / complex)")}
		lines := []string{brandStyle.Render("Settings"), m.pickerPrompt(), ""}
		indices := m.settingIndices()
		for _, i := range indices {
			lines = append(lines, m.settingsRow(i, settingLabels[i], rows[i]))
		}
		if len(indices) == 0 {
			lines = append(lines, "No matching controls")
		}
		if m.pickerFilter == "" {
			if m.settingsIdx >= 2 && m.settingsIdx <= 4 {
				lines = append(lines, "", mutedStyle.Render("Jev uses paid TypeSafe calls. Kev runs locally and needs consent for private context."),
					mutedStyle.Render("Jev  "+firstNonEmpty(m.systemOneModel, "jev-latest")+" · "+firstNonEmpty(m.systemOneRelease, "release unknown")+" · "+firstNonEmpty(m.systemOneHealth, "health unknown")+" · "+firstNonEmpty(m.systemOneCalibration, "not calibrated")))
			}
			lines = append(lines, "", titleStyle.Render("Session"), softStyle.Render("Model   "+firstNonEmpty(m.modelName, "pending")), softStyle.Render("Usage   "+m.usageSummary()+" · "+usageScope), softStyle.Render("Memory  "+learning))
		}
		if m.startupBackup != "" && m.pickerFilter == "" {
			lines = append(lines, mutedStyle.Render("Migration backup   "+m.startupBackup))
		}
		hint := "↑↓ select   ←→/Space change   Ctrl+F search   Esc close"
		if m.width < 60 {
			hint = "Space change · Esc back"
		}
		return detailPage(lines, hint, m.width, m.height)
	case screenMode:
		modes := []string{"auto", "ask", "plan", "agent"}
		lines := []string{brandStyle.Render("Interaction mode"), titleStyle.Render("Choose how Kyrozen responds"), mutedStyle.Render("↑↓ select  Enter confirm  Esc cancel"), ""}
		for index, mode := range modes {
			cursor, style := mutedStyle.Render("·"), softStyle
			row := lipgloss.NewStyle().Padding(0, 1)
			if index == m.modeIdx {
				cursor, style = brandStyle.Render("›"), titleStyle
				row = row.Background(lipgloss.Color(surfaceHi))
			}
			lines = append(lines, row.Render(cursor+" "+style.Render(mode)))
		}
		body = strings.Join(lines, "\n")
	case screenPermissions:
		choices := []struct{ mode, title, detail string }{
			{"ask", "Ask before changes", "Confirm writes, shell, Git, browser, plugin tools, and sensitive reads."},
			{"full_jev", "Full access with Jev detection", "Jev checks sensitive and high impact actions; uncertain checks ask you."},
			{"full", "Full access without Jev protection", "Run within configured capability and workspace limits."},
		}
		lines := []string{m.setupTitle("Permissions", 3)}
		for index, choice := range choices {
			label := "  " + choice.title
			if index == m.permissionIdx {
				label = amberStyle.Render("› " + choice.title)
			}
			lines = append(lines, label)
		}
		lines = append(lines, mutedStyle.Render(choices[m.permissionIdx].detail), m.chooseHint())
		body = strings.Join(lines, "\n")
	case screenQuestion:
		body = m.questionBody()
	case screenPlan:
		body = m.planModal(maxInt(1, modalWidth-4))
	case screenGithubAuth:
		body = brandStyle.Render("GitHub authentication") + "\n" + titleStyle.Render("Sign in through GitHub CLI") + "\n\n" +
			softStyle.Render("OpenKyrozen will suspend the TUI while gh opens the browser login for "+firstNonEmpty(m.githubHostname, "github.com")+".") +
			"\n" + mutedStyle.Render("Credentials remain owned by gh and are never read by OpenKyrozen.") +
			"\n\n" + greenStyle.Render("Enter  continue") + "    " + redStyle.Render("Esc  cancel")
	case screenError:
		body = redStyle.Render("Error") + "\n" + softStyle.Render(m.errorText) + "\n" + mutedStyle.Render("Enter / Esc back")
	}
	return m.bottomSheet(background, body)
}

func (m model) planPageHeight() int {
	return maxInt(1, minInt(m.height-9, m.height/2))
}

func (m model) planLines(width int) []string {
	if m.pendingPlan == nil {
		return nil
	}
	lines := []string{softStyle.Render(m.pendingPlan.summary), ""}
	for index, step := range m.pendingPlan.steps {
		lines = append(lines, titleStyle.Render(fmt.Sprintf("%d. %s", index+1, step.title)), softStyle.Render(step.description))
		for _, criterion := range step.acceptance {
			lines = append(lines, mutedStyle.Render("   ✓ "+criterion))
		}
	}
	return strings.Split(lipgloss.Wrap(strings.Join(lines, "\n"), maxInt(1, width), ""), "\n")
}

func (m model) planMaxScroll() int {
	modalWidth := maxInt(1, m.width-2)
	return maxInt(0, len(m.planLines(maxInt(1, modalWidth-4)))-m.planPageHeight())
}

func (m *model) scrollPlan(delta int) {
	m.planScroll = maxInt(0, minInt(m.planMaxScroll(), m.planScroll+delta))
}

func (m model) planModal(width int) string {
	if m.pendingPlan == nil {
		return brandStyle.Render("Plan proposal")
	}
	lines := m.planLines(width)
	pageHeight := m.planPageHeight()
	start := maxInt(0, minInt(m.planScroll, maxInt(0, len(lines)-pageHeight)))
	end := minInt(len(lines), start+pageHeight)
	position := mutedStyle.Render(fmt.Sprintf("Lines %d–%d of %d  ·  ↑↓/PgUp/PgDn scroll", start+1, end, len(lines)))
	header := brandStyle.Render("Plan proposal") + "\n" + titleStyle.Render(fmt.Sprintf("%s · v%d", m.pendingPlan.title, m.pendingPlan.version))
	footer := position + "\n" + greenStyle.Render("A / Enter  accept") + "    " + amberStyle.Render("R  revise") + "    " + redStyle.Render("C / Esc  cancel")
	if m.height < 15 || m.width < 63 {
		action := greenStyle.Render("A accept") + "  " + amberStyle.Render("R revise") + "  " + redStyle.Render("C cancel")
		position = mutedStyle.Render(fmt.Sprintf("%d–%d / %d · ↑↓", start+1, end, len(lines)))
		return header + "\n" + strings.Join(lines[start:end], "\n") + "\n" + position + "\n" + action
	}
	return header + "\n\n" + strings.Join(lines[start:end], "\n") + "\n\n" + footer
}

func (m model) approvalBody() string {
	action := greenStyle.Render("Y / Enter  approve") + "    " + redStyle.Render("N / Esc  deny")
	if m.width < 45 {
		action = greenStyle.Render("Y approve") + "  " + redStyle.Render("N deny")
	}
	lines := []string{amberStyle.Render("Approval required"), titleStyle.Render(m.approvalTool), m.approvalView.View()}
	if m.height >= 12 {
		lines = append(lines, mutedStyle.Render("↑↓ / PgUp PgDn  inspect arguments"))
	}
	return strings.Join(append(lines, action), "\n")
}

func (m model) setupTitle(title string, stage int) string {
	if m.onboardingKind == "new" {
		return brandStyle.Render(fmt.Sprintf("Setup %d/3   %s", stage, title))
	}
	return brandStyle.Render(title)
}
func (m model) pickerPrompt() string {
	if m.pickerSearching {
		return brandStyle.Render("Search  " + m.pickerFilter + "▏")
	}
	if m.pickerFilter != "" {
		return mutedStyle.Render("Filter  " + m.pickerFilter)
	}
	return mutedStyle.Render("Ctrl+F search")
}

func (m model) chooseHint() string {
	if m.width < 42 {
		return mutedStyle.Render("Enter · Esc back")
	}
	return mutedStyle.Render("↑↓ select   Enter choose   Esc back")
}
func (m model) questionBody() string {
	if m.pendingQuestion == nil || len(m.pendingQuestion.questions) == 0 {
		return titleStyle.Render("Clarification")
	}
	q := m.pendingQuestion.questions[minInt(m.questionIdx, len(m.pendingQuestion.questions)-1)]
	title := fmt.Sprintf("Question %d of %d", m.questionIdx+1, len(m.pendingQuestion.questions))
	if q.header != "" {
		title += "   " + q.header
	}
	lines := []string{brandStyle.Render(compactText(title, m.width-2)), softStyle.Render(q.prompt)}
	choices := make([]string, 0, len(q.choices)+2)
	for _, choice := range q.choices {
		choices = append(choices, choice.label)
	}
	choices = append(choices, "Other (write an answer)", "Skip")
	selected := minInt(m.choiceIdx, len(choices)-1)
	// Window the choices around the current answer. Keep the prompt, selected
	// description and actions in the sheet even when the terminal is short.
	width := maxInt(1, m.width-2)
	prompt := ansiWrap(lines[1], width)
	prompt = limitRows(prompt, maxInt(1, m.height/4))
	lines[1] = prompt
	description := ""
	if selected < len(q.choices) && q.choices[selected].description != "" {
		description = limitRows(ansiWrap(q.choices[selected].description, width), maxInt(1, m.height/5))
	}
	available := maxInt(1, m.height-5-lipgloss.Height(prompt))
	if description != "" {
		available = maxInt(1, available-lipgloss.Height(description))
	}
	start := maxInt(0, selected-available+1)
	for i := start; i < minInt(len(choices), start+available); i++ {
		text := compactText(choices[i], width-2)
		if i == selected {
			lines = append(lines, brandStyle.Render("› "+text))
		} else {
			lines = append(lines, "  "+text)
		}
	}
	if description != "" {
		lines = append(lines, mutedStyle.Render(description))
	}
	return strings.Join(append(lines, m.chooseHint()), "\n")
}

func (m model) formBody(title, description, field, actions string) string {
	width := maxInt(1, m.width-2)
	// Reserve a row for the value and actions before wrapping provider feedback.
	help := limitRows(ansiWrap(description, width), maxInt(1, m.height-6))
	box := contextStyle.Copy().MaxWidth(width).Render(field)
	if width < 28 {
		actions = "Enter save · Esc back"
	}
	return strings.Join([]string{title, softStyle.Render(help), box, mutedStyle.Render(actions)}, "\n")
}
