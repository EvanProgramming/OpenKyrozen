# Usage guide

This is the shortest path from an installed OpenKyrozen command to useful work.

## Choose a workspace

```bash
kyrozen                         # persistent global workspace
kyrozen --project /path/to/repo # operate on a project
kyrozen --global                # explicit spelling of the global mode
```

To use the same workspace through the API:

```bash
kyrozen-api --project /path/to/repo --port 8000
```

## Work in the terminal

On first launch, choose a provider, enter its key if prompted, choose a model, and review permissions. Open `/settings` later to change terminal preferences.

| To | Use |
| --- | --- |
| Send a message, or queue it while Kyrozen works | Enter |
| Add another line to your draft | Ctrl+J |
| Find an action while keeping your draft | Ctrl+P, then type to filter |
| Read earlier messages and return to the latest reply | Mouse wheel or PgUp/PgDn, then End |
| Expand or collapse a tool result | Click its summary, or use Ctrl+R for the latest visible result |
| Switch projects and chats | Ctrl+B |
| Read project instructions or inspect tasks and usage | `/instructions`, `/tasks`, `/usage` |

Open `/queue` to review follow-ups for the current chat. Enter edits the selected message, D removes it, and R resumes a paused queue. Drafts and queues are kept per chat while the terminal is open.

## Interaction modes

| Mode | Use | Boundary |
| --- | --- | --- |
| ask | Explain, inspect, and research | Read and network operations |
| plan | Explore a task and prepare a reviewable plan | Read and network operations |
| agent | Execute accepted or explicitly requested work | Configured capabilities and approvals |
| auto | Route each request to Ask or Plan | Inherits the routed mode |

Set the preference with /mode auto, /mode ask, /mode plan, or /mode agent. Plan acceptance is explicit: use the UI action or /plan accept.

## Common commands

| Command | Purpose |
| --- | --- |
| /provider | Change the active provider |
| /model | Pin one main-agent model or restore automatic selection |
| /api_key | Change the active provider key |
| /mode ... | Change interaction mode |
| /agent auto\|coder\|researcher | Select the learning profile |
| /skills | Show built-in, local, and learned skills |
| /graph status\|refresh\|open | Inspect or refresh the private project graph |
| /learning status\|metrics\|evidence <id> | Inspect learning state |
| /memory why <claim-id> | Inspect claim provenance |
| /self-learning | Configure learning features |
| /decision-assist jev\|kev\|off | Enable or disable Jev/Kev decision checks |
| /system-one jev\|kev\|off | Configure typed routing decisions |
| /update | Update the installed runtime and bundled tools |
| /quit | Exit |

Type / at the start of a line to open the command palette. A slash inside a URL, path, or normal sentence remains ordinary text.

## HTTP API

Start the server with `kyrozen-api` from a source install. The v3.0.0 release names this command `kyrozen-web`. In another terminal, check its health:

```bash
curl http://127.0.0.1:8000/api/health
```

For LAN or container use, bind explicitly and set a token:

```bash
KYROZEN_SERVER_TOKEN=change-me kyrozen-api --host 0.0.0.0 --port 8000
```

See the [API guide](api.md) for authentication, streaming, and route details.
