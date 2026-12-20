# NeoHM

NeoHM is a menu bar app for macOS, and a tray app for Windows and Linux, that controls Home Assistant devices, built with NSGo. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code.

## Principles

- Keep all Go code, `nsgo.yaml` and YAML message catalogs in `source/`; run Go and NSGo commands there. Keep internal documentation at the repository root and under `docs/`.
- Keep the website's React and Vite sources in `website/`; run Bun commands there.
- Prefer `nsgo/ui` semantic components styled through `neohmTheme` over custom widgets; use `nsgo/base` and `core.Canvas` only for NeoHM-specific remote controls and device scenes.
- Add user-visible text to every `source/locales/<tag>.yaml` catalog (keeping Korean dependency supplies in `source/locales/ko.yaml`), then run `go tool nsgo i18n`.

## Working with the user

- Never create sub-Agents or Git worktrees; work directly in the current checkout.
- Do not commit, tag, push or publish without explicit authorization.
- An explicit request to publish a named version authorizes the [Releasing](README.md#releasing) steps, including the release commit, tag and pushes. Requests to prepare a release, edit documents or record release rules do not.

## Verification

From `source/`, run `go tool nsgo check`, `go test ./...`, and `go tool nsgo test -target macos` on macOS, following [Development](README.md#development). A green headless run does not prove native behavior: review UI changes in a desktop session.

## Documentation

- Update a document only when a fact its reader needs changes, and repair touched documents instead of only appending.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries and reasons, not names, fields, defaults or step-by-step behavior.
- Keep each document within its budget; check its size after editing and trim it before handing off when it is over.
- Record user-visible outcomes as single-sentence bullets (≤120 characters, plain user impact) with references like `(#12 by @alice)` in a kebab-case file under `changelog.d/`.
- Head `changelog.d/` fragments with Keep a Changelog `###` types (`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`), never edit `CHANGELOG.md` directly for unreleased work, and group related changes into one fragment.
- At release time, rewrite `CHANGELOG.md` from `changelog.d/` as one flat, scannable release section and delete the consumed fragments.
- Do not add roadmap files in the repository; track planned work and gaps in GitHub Issues.
- Keep `README.md` at the root and `docs/readme/README.zh-CN.md` (plus any other `docs/readme/README.<lang>.md`) equivalent; everything else, including code comments, is English.
- Keep documentation on the code branch and reconcile it during merges.
- In summaries and release notes, describe only what was added, changed or removed; omit testing details unless asked.
