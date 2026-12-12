# Desktop feature coverage

The conversation uses the V3 agent in the selected actor, workspace, and session. Native code renders provider output and runtime decisions. It submits user choices back to the same permission, task, and tool services used by the terminal. Use the desktop command picker by typing a slash at the start of the composer.

| V3 workflow | Mac entry point | Behavior to verify |
|---|---|---|
| Chat, streaming, attachments, modes, cancellation | Conversation composer, mode menu, and Stop | A local provider can deliver partial output before finishing. File attachments undergo runtime size and path checks. |
| Tool execution, receipts, approvals | Conversation and activity inspector | Each permitted tool goes through the shared registry. Allow becomes available after the complete review payload arrives. The action and outcome remain distinguishable. |
| Clarification, Strategic Plan, Working Plan | In-conversation review and activity inspector | Answers reference the pending question. Acceptance references the reviewed plan ID, version, and fingerprint. Task progress comes from typed runtime events. |
| Open and switch projects or global chats | Sidebar, Open Project, New Conversation | A chat retains its project binding. The last selection is restored when visible to the current actor. Project deletion identifies the folder that will move to Trash. |
| Journals, history, rollback | Workspace Tools → History | Inspect the checkpoint and confirm against the displayed head. The restored journal and recorded files follow existing runtime semantics. |
| Delegation, independent reviews, durable tasks, schedules | Inspector and Workspace Tools → Agents, Tasks, Schedules | Inspect the run or task, submit an assignment, request cancellation or resume, and inspect scheduled job state. |
| Privacy-scoped memory and learning | Workspace Tools → Memory, Learning | Search with speaker, audience, and channel. Inspect claim provenance, manage proposals, review evidence, replay or omission results, and import or export capsules. |
| Skills, plugins, project instructions, graph | Workspace Tools → Skills and Project Graph, Settings → Agent | Install or roll back skills. Open the project’s plugins folder. Project instructions use standard config precedence. Search graph nodes, inspect neighbors, refresh the index, or find a path. |
| Providers, credentials, routing, cost | Settings → Providers, Workspace Tools → Usage | Configure a hosted, local, or custom profile. Set model slots, per-role YAML settings, and additional provider credentials. Inspect costs at installation, workspace, or session scope. |
| Jev, Kev, and permission modes | Settings → Agent | Decision Assist and System One retain the runtime's consent and policy controls. |
| GitHub and browser tools | Settings → Integrations | Use the existing GitHub device sign-in. Provision or repair the matching Chromium in the user cache. |
| REST, webhooks, MCP | Settings → Integrations, Workspace Tools → Integrations | The optional loopback listener requires an access token. Startup, webhook test delivery, and MCP calls follow existing web capability rules. |
| Voice, migration, benchmarks and updates | Composer microphone, spoken replies, Workspace Tools → Maintenance, application menu | macOS supplies speech input/output. Migration and benchmark actions use the existing commands with explicit inputs. Update checks select a matching Mac archive. |

## What the automated checks establish

- The Swift inventory test compares the actual workspace form catalog and the native equivalents above with every method/path pair in the generated [runtime inventory](tool-inventory.md). Browser cookies, speech, streaming, and MCP have explicit interface equivalents. It also compares the native command picker to the terminal command registry.
- The Python inventory test constructs the desktop runtime in an isolated home and compares its real tool names to the published registry. This proves registration. Individual tool behavior is covered by the repository's provider, tool, permissions, and integration suites.
- The desktop bridge and Swift tests cover protocol framing, long payloads, session isolation, guarded mutations, approval assembly, delegated actions, and rollback. Packaged smoke checks launch the interpreter after moving the ZIP into a clean home. UI acceptance uses a local provider and separate project and captures the actual Mac window.

External credentials, local model availability, and optional OS permissions still apply to the corresponding integrations. Fixture tests do not exercise live provider accounts. See the [Mac build guide](desktop.md) for packaging and verification commands.
