# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`shoulder` lets an agent watch and drive a live terminal session (or the user's browser tabs) over plain `curl`. Single Go binary, `package main`, flat layout. Module `github.com/boldsoftware/shoulder`; releases via goreleaser (`-X main.version`), linux/darwin only, `CGO_ENABLED=0`.

## Commands

CI (`.github/workflows/test.yml`, ubuntu + macos) runs exactly these; all must pass:

```sh
gofmt -l .                 # must print nothing
go mod tidy && git diff --exit-code go.mod go.sum
go vet ./...
go test -race ./...
```

- Single test: `go test -race -run TestName .`
- `go test -short ./...` skips tests that launch a real Chrome (they also skip if no Chrome binary is found).
- `SHOULDER_TEST_HEADFUL=1` enables the profile tests that open visible Chrome windows.
- Safari tests skip without `osascript`/`osacompile` (i.e. off macOS).
- Run locally: `go run . [-- command]`, `go run . browser [chrome|safari]`, `go run . ls`, `go run . share <name>`.

## Architecture

**One process, one session.** `main.go` parses the subcommand (`browser`, `share`, `ls`, `version`, default = run a command), shows the *first screen* (choose terminal/Chrome/Safari, transport, read-only), then runs the session in-process. There is no daemon/attach/linger anymore (see commit ec69159). Session state lives under `$XDG_CACHE_HOME/shoulder/<name>/`. `$SHOULDER` is set inside a session to block accidental nesting (`-nested` overrides).

**`server.go` — the session.** `server` owns the command's PTY (`creack/pty`), keeps a terminal emulator (`screen.go`, `charmbracelet/x/vt`) in step so the screen can be rendered as text/ANSI for agents, and serves HTTP:
- `/ctl/*` — control API, only on the session's Unix socket (the person's own terminal uses it: start, share, attach, kind, browser, activity, quit).
- `/{token}/{rest...}` — the agent API. Two tokens per session: read-write and read-only (short codes from `names.go`).

**`share.go` — transports.** A share is an extra listener exposing only the agent API: Unix socket (default), localhost TCP, all interfaces, the machine's Tailscale IP, or an ephemeral tailcat node (`github.com/tailscale/tailcat`). Each share produces the `curl` line the user pastes to the agent.

**`guide.go` — the agent's docs.** `GET <url>/` returns a self-describing guide; the paste line is just that one curl. When adding/changing endpoints, update the guide text too — it's the only documentation the agent sees.

**Browser sharing** replaces the PTY with a `browser` interface (`browser.go`), whose implementations are:
- `chrome.go` — chromedp over the DevTools protocol. Read the long header comment before touching it: the user's own Chrome (≥144) is found via `DevToolsActivePort`, each new connection triggers an "Allow remote debugging?" prompt so exactly **one** connection is kept for the whole share, and shoulder must **never close the user's tabs or Chrome** (contexts use `WithDetachOnCancel`; only agent-opened tabs and hidden `chrome://version` pages get closed). `chrome_safety_test.go` enforces both invariants. Also supports a standalone Chrome with its own profile in the config dir.
- `safari.go` — AppleScript/JXA via `osascript`. No real input: click/type/key return `errNoRealInput` and the endpoints fall back to simulated input via page scripts.
- `pagescripts.go` — JS injected into pages (read, click, type helpers; elements numbered in `window.__shoulder`). Runs in an isolated world in Chrome, the page world in Safari.
- `browserui.go` — the person's side: first-screen browser choice and the live activity view while sharing.

Endpoints in `browser.go` are written once against the `browser` interface (`postClick`, `postType`, `getPage`, ...); new browser capabilities go in the interface, then each implementation.

## Env vars

`SHOULDER_CHROME_DIR` (Chrome user data dir), `SHOULDER_STANDALONE_DIR` (standalone Chrome's user data dir), `SHOULDER_DEVTOOLS` (connect to a browser's DevTools at `http://host:port` instead of a local profile, e.g. one in a VM), `SHOULDER_HOST_HEADERS_FILE` (extra request headers for given hosts, e.g. a Cloudflare Access token; format in `headers.go`), `SHOULDER_CHROME` (Chrome executable), `SHOULDER_DEBUG` (chromedp logging).
