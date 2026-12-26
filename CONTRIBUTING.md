# Contributing to Arman VPN

Thanks for helping! This project is an unofficial Firefox VPN client: a Go
core (`core/`) plus a Flutter app (`app/`) for Windows, Linux, macOS and
Android. This page is the short path in; the deep references already exist
and are linked below.

## Before you start

- **Small fixes** (typos, docs, a clear bug with a test): open a PR directly.
- **Large or behavior-changing work** (new features, protocol, routing, TUN,
  sign-in, updates): open an issue first and describe the problem and your
  planned approach, so the work is not duplicated or rejected late.
- Check the open issues and pull requests first — someone may already be on it.
- Security problems do **not** belong in public issues; see
  [SECURITY.md](SECURITY.md).

## Where things live

| Area | Start here |
| --- | --- |
| Core architecture and layout | [core/doc/ARCHITECTURE.md](core/doc/ARCHITECTURE.md) |
| Development workflow, toolchain, checks | [core/doc/DEVELOPMENT.md](core/doc/DEVELOPMENT.md) |
| How to scope a change end to end | [core/doc/CHANGE-GUIDE.md](core/doc/CHANGE-GUIDE.md) |
| Sign-in, sessions, configuration | [core/doc/AUTHENTICATION.md](core/doc/AUTHENTICATION.md), [core/doc/SESSIONS.md](core/doc/SESSIONS.md), [core/doc/CONFIGURATION.md](core/doc/CONFIGURATION.md) |
| Flutter app model | [app/README.md](app/README.md) |
| Docker / OpenWrt / browser sign-in | [docs/](docs/) |

## Making a change

1. Fork the repository and branch from `main`.
2. Make the smallest coherent change; preserve unrelated behavior and
   configuration. Runtime code lives in `core/internal/`, one package per
   responsibility, with tests next to the code.
3. Add or update tests for behavior you change. Use synthetic credentials and
   mocked transports in tests — never a real Mozilla account or token.
4. Update the owning document when a contract changes (settings, sign-in
   steps, dashboard API, release process).
5. Do not run `go mod tidy` or upgrade dependencies as part of an unrelated
   edit; dependency changes need their own compatibility review.

## Checks

Core (from `core/`, the directory containing `go.mod`):

```sh
gofmt -w <touched files>
go test -count=1 -timeout=15m ./...
go vet ./...
```

App (from `app/`):

```sh
flutter analyze
flutter test
```

Documentation-only changes need link and language checks, not a live account
or a running proxy. In your PR, state which checks you ran and which you
could not (for example a platform you do not have).

## Pull requests

- One logical change per PR; keep unrelated refactors out.
- Explain the problem, the before/after behavior, and how you verified it.
- Screenshots or a short recording for UI changes.
- Never include tokens, session files, private keys, or unredacted logs in a
  PR, issue, or commit. Redact account emails and server credentials from
  logs before posting.

## Translations

UI strings live with the app and the core dashboard. When you add or change a
string, update every language file that carries it, keep placeholders
identical, and note in the PR which languages you could not verify.
