# OpenKyrozen documentation

This index covers the current product guides, developer references, and dated engineering records. Start with a task below; use the linked source files when an implementation detail must be checked.

## Getting started

| I want to… | Read |
|---|---|
| Check what shipped in v3.0.0 | [Release results and skipped evaluations](v3-finalization-status.md) |
| Use the Mac app or build a desktop bundle | [Mac desktop app](desktop.md) · [Desktop feature coverage](desktop-parity.md) |
| Install, update, or recover OpenKyrozen | [Installation](installation.md) |
| Choose a workspace and learn the interaction modes | [Usage](usage.md) · [Commands](commands.md) |
| Choose a provider, set model defaults, or configure environment values | [Providers](providers.md) · [Configuration](configuration.md) |
| Understand what the agent can do and how components fit together | [Architecture](architecture.md) · [Runtime inventory](tool-inventory.md) |

## Product guides

| Area | Guides |
|---|---|
| Safety and deployment | [Security and permissions](security.md) · [API, web, and MCP](api.md) · [Troubleshooting](troubleshooting.md) |
| Data and outcomes | [Memory and storage](memory-and-storage.md) · [Tasks and automation](tasks-and-automation.md) · [History and rollback](history-and-rollback.md) · [Usage and cost](usage-and-cost.md) |
| Tool execution | [Shell execution and process handles](shell-tools.md) · [Large tool outputs](tool-output-artifacts.md) |
| Improvement and extension | [Self-learning](self-evolution.md) · [Extensions](extensions.md) · [Sub-agents](subagents.md) · [Project intelligence](native-project-intelligence.md) |
| Decision and prompts | [Jev Decision validation](decision-assist-validation.md) · [System One benchmark](system-one-benchmark.md) · [Compact prompts and discovery](prompt-discovery.md) · [Fast mode benchmark](fast-mode-benchmark.md) |
| Compatibility | [Legacy protocol lifecycle](legacy-protocol-compatibility.md) |
| Project direction | [Runtime roadmap](agentic-runtime-roadmap.md) · [Project comparison](comparison.md) |

## Build, contribute, and review evidence

- [Development guide](development.md) and [contributor guide](../CONTRIBUTING.md) cover setup, layout, checks, and pull requests.
- [V3 matched evaluation](v3-evaluation.md) documents the frozen cohort, independent checks, and spend controls.
- [V3 release evidence](v3-release-evidence.md) documents signed, exact-candidate gates and the six-platform test and soak evidence workflow.
- [Reports index](reports.md) explains the dates, scope, and limits of recorded audits, validation runs, and benchmarks.
- [Modular refactor validation](modular-refactor-validation.md), [production audit](production-audit-2026-10-04.md), [shipping audit](production-shipping-audit-2026-10-04.md), and [self-learning audit](self-learning-audit-2026-10-03.md) preserve historical evidence.
- [Ubuntu CI mirror repair](superpowers/plans/2026-11-11-ci-ubuntu-mirror.md) records signed archive retrieval and unchanged release acceptance requirements.
- [Code investigation fixture verification](superpowers/plans/2026-11-12-qa-fixture-verification.md) records source-fact scoring, the route fixture correction and fresh-cohort requirements.
- [V3 architecture ownership plan](superpowers/plans/2026-10-07-v3-issue-227.md) records the scoped implementation and verification for issue #227.
- [V3 provider contract plan](superpowers/plans/2026-10-08-v3-issue-228.md) records the structured response and compatibility migration for issue #228.
- [V3 provider error plan](superpowers/plans/2026-10-09-v3-issue-231.md) records typed failures, cancellation and bounded retry for issue #231.
- [V3 authoritative tool catalog plan](superpowers/plans/2026-10-09-v3-issue-232.md) records registry ownership and schema/policy migration for issue #232.
- [V3 typed tool results plan](superpowers/plans/2026-10-11-v3-issue-235.md) records typed execution outcomes, error codes, observer propagation, and compatibility for issue #235.
- [V3 security boundary plan](superpowers/plans/2026-10-11-v3-issue-261.md) records capability intersection, structured approvals, delegated scope, and verification for issue #261.
- [V3 typed invocation plan](superpowers/plans/2026-10-11-v3-issue-233.md) records JSON-object executor contracts, schema enforcement, MCP routing, and compatibility for issue #233.
- [V3 native provider tools plan](superpowers/plans/2026-10-12-v3-issue-229.md) records native tool requests, correlated replies, continuation pinning, and verification for issue #229.
- [V3 structured provider streaming plan](superpowers/plans/2026-10-12-v3-issue-230.md) records typed stream events, adapter integration, terminal-state guarantees, and validation for issue #230.
- [V3 SQLite migration plan](superpowers/plans/2026-10-14-v3-issue-264.md) records ordered schema migrations, backups, persisted approval history, and verification for issue #264.
- [V3 Working Plan contract](superpowers/plans/2026-10-14-v3-issue-241.md) records plan ownership, complexity policy, lifecycle, persistence, and verification for issue #241.
- [V3 atomic Working Plan edits](superpowers/plans/2026-10-16-v3-issue-242.md) records revision-checked operations, atomic persistence, ordering, dependencies, and validation for issue #242.
- [V3 Strategic Plan contract](superpowers/plans/2026-10-16-v3-issue-245.md) records approval versions, execution bounds, task links, and acceptance evidence for issue #245.
- [V3 Strategic Plan reapproval](superpowers/plans/2026-10-16-v3-issue-246.md) records revision materiality, pending-mutation pause, and atomic reapproval for issue #246.
- [V3 plan index](superpowers/plans/index.md) links the issue-specific implementation plans and identifies their coverage.
- [V3 execution receipt implementation plan](superpowers/plans/2026-10-14-v3-issue-236.md) records receipt identity, explicit task binding, structured effect verification, compatibility, and validation for issue #236.
- [V3 runtime events implementation plan](superpowers/plans/2026-10-14-v3-issue-255.md) records the canonical event contract, correlation, interface adapters, and validation for issue #255.
- [V3 canonical conversation history plan](superpowers/plans/2026-10-15-v3-issue-247.md) records the private journal, runtime integration, history checkpoints, context accounting, and validation for issue #247.
- Machine-readable audit receipts and benchmark inputs remain beside their corresponding reports under `docs/` and `docs/benchmarks/`.

The repository's [English overview](../README.md) links here. Technical guides are maintained in English; README translations provide localized entry points.

- [V3 finalization execution plan](superpowers/plans/2026-11-07-v3-finalization.md)
