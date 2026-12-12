# OpenKyrozen for Mac

The native app supports macOS 15 and later. It uses the system’s Liquid Glass controls on macOS 26. It runs the same Python agent, permission checks, encrypted provider configuration, and local storage as the terminal interface.

## Open the app

1. Choose the ZIP matching **About This Mac**. Use `arm64` for Apple silicon or `x86_64` for Intel. Branch builds are available as the **OpenKyrozen-macOS** artifacts of the macOS desktop workflow after its packaged checks pass.
2. Extract the archive and move **OpenKyrozen.app** to Applications. Branch builds are ad-hoc signed. Public distribution through Gatekeeper requires a Developer ID-signed, notarized build.
3. Open a project or work in the global workspace. Choose a provider in Settings or when you start a conversation. A hosted provider requires its credential. Local Ollama requires a running service with an installed model.
4. Use **Conversation → Workspace Tools** for tasks, schedules, memory, learning, history, usage, and project graph exploration. The toolbar inspector shows the current run. Select **Settings → Integrations** to install Chromium or start an authenticated loopback REST/MCP service.

Open a trusted workspace. The runtime loads its project configuration, Python plugins, and bundled plugins on binding a session. Use the workspace and actor associated with an existing conversation to access its history. Use the history preview before restoring files. Moving a project to Trash also moves the actual folder.

Closing the last window keeps the app and scheduler running. Quit OpenKyrozen to stop its scheduler. Browser support and external tools or model services can require a download on first use. Native dictation requests microphone and speech permissions when you use it. Additional provider credentials saved in the Mac app use Keychain. Active provider setup continues to use OpenKyrozen’s encrypted credential flow.

## Interface design

SwiftUI supplies the window, sidebar, inspector, toolbars, sheets, Settings, and native text input. The composer uses the system glass material when available. Transcripts, code, and tool details use reading surfaces with semantic foreground colors. Design review follows the [Apple Design Skill](https://github.com/dickwu/apple-design-skill/tree/244c4464ceac61de5aedbf5e406fe4734bade999) and [Apple’s Liquid Glass guidance](https://developer.apple.com/documentation/technologyoverviews/adopting-liquid-glass).

![OpenKyrozen project conversation and tool activity in dark appearance](../desktop/screenshots/workspace-dark.png)

[View the restored conversation in light appearance](../desktop/screenshots/workspace-light.png).

## Build and test

Building requires macOS, Xcode 26, Python 3.12 or 3.13, and `uv`. Building an Intel runtime from Apple silicon also requires Rosetta. Building fetches pinned runtimes and wheels. The finished app runs without a separate Python environment.

```sh
swift test --package-path desktop
python3.12 desktop/packaging/build.py --arch arm64
python3.12 desktop/packaging/smoke.py build/desktop/arm64/OpenKyrozen-3.0.0-arm64.zip arm64
python3.12 desktop/UITests/run.py build/desktop/arm64/OpenKyrozen.app
```

For Intel, substitute `x86_64` for `arm64`. GUI acceptance requires XcodeGen and an interactive macOS desktop. Builds land in `build/desktop/<architecture>/`. The packager emits a relocatable app, ZIP, and SHA-256 file. **Check for Updates** searches GitHub releases for a newer matching desktop download.
