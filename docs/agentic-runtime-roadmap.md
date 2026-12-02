# Agentic runtime roadmap

OpenKyrozen now has one durable interaction state machine across the classic
CLI, Bubble Tea TUI, web UI, REST, and SSE. Ask and Plan are read-only; accepted
plans become evidence-gated `TaskManager` work in Agent mode. V3 supports native tool calls on capable providers, archives older tool results and compacts history while preserving call and reply identities. Managed shell commands can use filesystem sandboxing on Linux and macOS. [Provider contracts](providers.md) · [Context and receipts](architecture.md) · [Sandbox availability](security.md)

## Further work

- Extend foreground turn steering across interfaces that can reconcile durable receipts after interruption.
- Extend resumable checkpoints for long-running work with outstanding questions or approvals.
- Add delivery channels that can display questions and plans and correlate the user's responses.

MCP remains intentionally non-interactive. Tool approvals remain distinct from
clarification questions on every future surface.

Chat-owned [sub-agent orchestration](subagents.md) now supplies parallel jobs,
independent sessions, cancellation between tools, structured results, automatic
read-only peer review and parent receipt reconciliation. Interrupted jobs are
reported on restart; mutations are never replayed automatically.

## Release acceptance

Run `make agent-acceptance` for the deterministic plan-to-deployment workflow.
`make wheel-smoke` repeats the same check against a newly installed wheel from
outside the checkout. It verifies plan approval, Agent-mode execution, durable
receipts, generated files, and a real loopback HTTP deployment without using a
provider key.

Live-provider validation is optional and must be reported as unverified unless
it is actually run. To exercise it manually, create a temporary project and
state database, then run the installed UI with the configured provider:

```bash
work_dir="$(mktemp -d)"
mkdir "$work_dir/project"
KYROZEN_DB_PATH="$work_dir/state.sqlite3" kyrozen --project "$work_dir/project"
```

Select Plan mode, request a small locally served page, accept the proposal, and
confirm the task receipts and deployment check before reporting a live pass.
