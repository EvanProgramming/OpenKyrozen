# OpenKyrozen v3.0.0 release status

OpenKyrozen v3.0.0 shipped on December 2, 2026. The signed tag points to `b63c9107970fa67fe8b219c0b1f6c48796608478`. The release contains the Python wheel, source distribution, TUI source archive, checksums and detached signatures. [Release notes and downloads](https://github.com/EvanProgramming/OpenKyrozen/releases/tag/v3.0.0)

| Check | Result for the released commit |
| --- | --- |
| Offline engineering gates | All 13 passed. The manifest identifies each gate, its evidence and the signing key. [Signed manifest](https://github.com/EvanProgramming/OpenKyrozen/releases/download/v3.0.0/v3-offline-manifest.json) · [Signature](https://github.com/EvanProgramming/OpenKyrozen/releases/download/v3.0.0/v3-offline-manifest.json.asc) |
| Local and platform tests | The local suite ran 1,923 tests with 33 skips. All six Linux, macOS and Windows jobs across Python 3.12 and 3.13 passed their 30-minute soaks. All four privileged Linux and macOS isolation jobs passed. [Platform results](https://github.com/EvanProgramming/OpenKyrozen/actions/runs/46877396036) · [Isolation results](https://github.com/EvanProgramming/OpenKyrozen/actions/runs/46877481953) |
| Live tool use | One task through the installed web API used `gemini-3.5-flash-lite`. It read a fresh TSV using the native file tool and returned the correct failed check and ticket. The tool request and final answer used two provider calls. [Release notes](https://github.com/EvanProgramming/OpenKyrozen/releases/tag/v3.0.0) |
| Public installation | The public installers passed on Ubuntu, macOS and Windows, including Windows PowerShell 5.1 and PowerShell 7. The English and Chinese install pages point to the release. [Installer results](https://github.com/EvanProgramming/OpenKyrozen/actions/runs/46887391680) |
| Formal live benchmarks | R259 (protocol recovery), R262 (replanning), R263 (matched task success) and R264 (request and token efficiency) were skipped and remain unmeasured. The maintainer closed both benchmark issues as not planned. [Matched comparison and protocol recovery](https://github.com/EvanProgramming/OpenKyrozen/issues/266) · [Replanning and churn](https://github.com/EvanProgramming/OpenKyrozen/issues/267) |

The browser UI bundled with V3 is unmaintained. The CLI and terminal UI are the maintained interactive interfaces. [Support](../SUPPORT.md)

## Implemented safeguards

- Matched evaluation now retains independent scope, original-test integrity, provider, process and worker-completeness evidence. Missing evidence fails closed. Recorded safety or provider failures require investigation and a fresh campaign. Provider health requires both the worker observation and the trusted parent's complete, settled physical-call journal. Malformed worker JSON is preserved as an incomplete result rather than losing the checkpoint.
- Responses terminal events reach clients after usage settlement. Cell verification waits for serial gateway cleanup before reading the journal; cancellation during that wait retains the completed worker trace. Unknown reservations remain held.
- Worker answers, receipts, task state and plan events require durable, parent-bound artifacts for independent review after workspace cleanup. Resume and completeness checks reject missing, modified or cross-row evidence. Protection probes use isolated temporary homes and a minimal environment before any provider credential lookup.
- DeepSeek has immutable CNY pricing, serial requests and fixed 2.032768 CNY worst-case reservations. The default cumulative cap is CNY 15. Explicit unlimited accounting preserves all prior charges and holds. Original source ledgers are read-only, copies deduplicate, and proven carried history expands to original attempt records. Smoke, retries and cohort share the ledger. Unknown use stays reserved.
- New and missing DeepSeek model slots both default to `deepseek-flash`; explicit saved model choices remain effective. Equal default slots do not demonstrate a model-selection benefit.
- DeepSeek's two-request native-tool smoke checks unpredictable arguments, correlated function-call output, final response and complete usage before the 180-row cohort layout. Gemini and native Panstar Auto check the same native continuation in each role slot, four requests in total.
- Each guarded provider then runs one protected V3 planning preflight: create and explicitly start a task, read a fixed file against its typed acceptance predicate, confirm its completed state and finish the response. Real native receipt identities, durable task criteria and immutable worker evidence must agree. Write/command/external-effect receipts fail the preflight even if files are later restored. At most six planning-preflight requests may reach the metered upstream; this limit does not change formal fixture execution. Before declaring success, the parent closes phase admission under the reservation lock and validates a snapshot containing all already-admitted requests. Later old-phase requests are refused even below the request limit; unsettled or extra calls cannot certify completion.
- Original fixture tests are OS-protected for both benchmark arms. The benchmark-only external shell broker enforces parent-owned bounds and request-bound tickets. Real macOS tests cover legitimate writes, protected-file attacks, narrow scope, output/exit/cancellation/timeout and frozen V2 compatibility.
- Process lifecycle audit persists scoped launch intent before dispatch and retains uncertain outcomes across restart. Historical PIDs are observation metadata, never authority to reattach, signal or replay. Audit failure cannot certify cleanup, and bounded audit writes preserve cancellation under SQLite contention.
- Learning promotion requires complete paired outcome, verification, cost, latency and regression measurements. Missing dimensions and old success-only replay records remain incomplete. Known failed effects replace unsupported final success claims with receipt-derived results, including valid structured child reports.
- The [public installation guide](https://kyrozen.chat/install/) links to the signed release.

The formal benchmark design covers 180 matched, 54 planning and 36 routing runs. The results of those campaigns would support comparative model claims. [Evaluation protocol](v3-evaluation.md)

## Owner acceptance amendment, 2026-11-11 (Asia/Shanghai)

The retired historical macOS incident is no longer a release blocker: the owner
explicitly waived its retrospective attribution and requested removal of the
canonical local failed soak record. No further incident-specific capture or
repetition is required. The external ledger records the scope/removal rather
than relabeling the old run as passed. This amendment supersedes older status
statements about that incident only. Current-candidate six-platform and
30-minute acceptance, Windows reliability and isolation require their own evidence.

## Historical qualification records

1. **Final actor/platform evidence:** fresh-process delegation, kernel UID ownership, immutable parent policy, read-scope protection and UID-based detached-process cleanup are implemented. All four Linux/macOS Python combinations passed the privileged suite for intermediate commit `c87ecef`; the earlier six-platform workflow also completed all six 30-minute soaks. Both results remain historical after source changes. The table above links the results for the released commit.
2. **R260 history and causal closure:** native Windows file-I/O evidence and controlled regressions now explain the owned-connection last-close mechanism at the unchanged five-second cancellation deadline. A separate historical readonly failure has an observed same-process live-database snapshot/sharing collision; a real three-arm CopyFile2 experiment reproduces SQLite READONLY and verifies the active-database exclusion. Independent review and owner adoption qualify R260 for intermediate signed `842588d`, using its fresh complete six-cell, platform, isolation and local evidence. Original failed captures and earlier BLOCKED reports remain unchanged. The first historical exception's exact connection/extended code and original unique trigger remain unknown; no unique historical attribution is claimed. This is a mechanism-level causal closure, not an acceptance transfer to later source changes. The signed v3.0.0 manifest records the final R260 result.
3. The [stable release procedure](v3-release-evidence.md#stable-v300) records how maintainers qualified and published the artifacts.

The full campaign requires a privileged disposable runner and executes real actor and descendant checks before credential lookup or model requests. The optional bounded component probe returns explicitly incomplete isolation evidence and cannot replace that preflight.

For a planning-only readiness check, append `--planning-preflight-only` to the existing guarded `python -m benchmarks.v3_deepseek` invocation. Preserve its exact signed source, output, budget database and original prior-ledger arguments. Success exits zero with `planning_preflight_passed`, while formal rows and release-completeness flags remain empty/incomplete. Remove only that flag to continue the same campaign: before credential lookup, resume rechecks the candidate/apparatus, fixed fixture and rendered prompt, exact settled call set and usage, contained worker evidence and actual verified completion. Failed or interrupted preflights stop and cannot automatically retry or start the cohort. Smoke, preflight and formal work share the original ledger and unchanged 2.032768 CNY per-request reservation. All unknown holds remain. The preflight contributes no row to the formal 180 or separate 54, and establishes no model-quality or release gate.

## Functional acceptance audit

The 266 source criteria were independently audited against implementation and regression bodies: 196 implemented-with-regression, 52 partial and 18 unproven at the audit baseline. Partial includes both concrete functional gaps and missing acceptance evidence. Those baseline counts are not a final acceptance result. Issue closure alone is not completion.

Implemented repairs cover unsuccessful provider finishes, native streaming, explicit task start/completion, immutable strategic objective anchors with scoped refinement, pinned Working Plans, unknown-effect restart protection, turn-scoped background cancellation, advisory-only Jev decisions and evidence-gated learning promotion. Strategic transitions now belong to `tasks.planning.PlanningService`; the interaction controller retains mode and question adaptation.

Native Agent, Ask and Plan paths use typed execution/control contracts. Plan proposals preserve explicit user acceptance, material revisions pause mutations, and safe narrowing preserves the existing automatic-acceptance policy. Lazy legacy helpers and reply-specific provenance keep literal native text intact through CLI/Web/TUI formatting and delegated synthesis. Complex read-only children can edit only their own internal plans and retrieve only their own tool artifacts, without receiving filesystem write authority.

Native context preflight now includes tool schema and continuation payload estimates, binds reported counts to provider/model/schema identity, and compacts old complete history units without splitting call/result groups. Overflow recovery retries only generation, once, before any emitted stream content; it cannot replay an executed tool. Prose-only task criteria remain pending unless trusted verification exists: a successful file write cannot certify an unrelated test or business outcome.

A premature final response with an unfinished Working Plan, or a missing required plan, receives one bounded structured continuation per turn. Both cases share that allowance; authority, cancellation and unknown effects still stop execution. The continuation refers to the pinned plan without repeating unbounded task criteria. Google and Vertex output usage includes thinking tokens, including cumulative streaming snapshots, without charging snapshots twice. Google product cost estimates use model-specific dated Standard rates and cache counts, preserving requested and served identity. Missing or invalid counters and unknown models retain unknown cost; summaries exclude unknown monetary amounts while retaining their coverage counts. These product estimates remain separate from the benchmark parent's cumulative budget. Focused and independent checks precede final-candidate acceptance.

The repaired 30-fixture cohort and observer/verifier identities are frozen before any paid run. Multi-file/API, refactor, Git and multi-turn context oracles retain the original comparison thresholds and shared physical success criteria.

## Evidence and constraints

- Approved execution plan: [V3 finalization](superpowers/plans/2026-11-07-v3-finalization.md).
- Windows candidate diagnostic: https://github.com/EvanProgramming/OpenKyrozen/actions/runs/42261579117
- Windows historical diagnostic: https://github.com/EvanProgramming/OpenKyrozen/actions/runs/42261682019
- Historical Windows load controls: https://github.com/EvanProgramming/OpenKyrozen/actions/runs/42288273719
- Intermediate four-platform privileged isolation: https://github.com/EvanProgramming/OpenKyrozen/actions/runs/42349253524
- Incomplete continuous Windows native capture: https://github.com/EvanProgramming/OpenKyrozen/actions/runs/42350403044
- Detailed local execution logs, 266 requirement/comment inventory and historical Windows artifacts are outside the checkout in `/Users/evangong/.codex/worktrees/openkyrozen-v3-evidence/`.
- The initial offline audit reconstructed settled 0.58291496 CNY plus held 0.000000000007 CNY, total 0.582914960007 CNY. This is historical exposure, not a live cumulative balance. Subsequent smoke, retry and cohort charges, including every unknown reservation, must be reconstructed from the original ledgers in the external exact-candidate evidence.

Historical results belong to their original commits. Release decisions use the signed engineering manifest and owner approval for the final candidate.
