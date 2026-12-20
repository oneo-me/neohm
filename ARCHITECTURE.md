# NeoHM architecture

NeoHM is a menu bar app for macOS, and a tray app for Windows and Linux, that reads and controls the devices of one Home Assistant instance. It is a single Go module under `source/`, built on NSGo with `nsgo/ui` semantic components and local NeoHM controls. Its interface is one panel anchored to the menu bar or tray icon, whose pages are Home, a device's page, an air conditioner's controls and Settings.

## Code map

| Path | Responsibility |
| --- | --- |
| `source/nsgo.yaml` | NSGo app configuration: identity, dark appearance, `Info.plist` keys, update public key, i18n source and build targets. |
| `source/main.go` | Entry point: `nsgo.Run` with `HideDock` and dark appearance, configuration loading and initial locale. |
| `source/app.go` | Application state, reactive signals, poller, optimistic local holds and Home Assistant service calls. |
| `source/tray.go` | `desktop.NewTray`, `desktop.OpenPanel`, application and tray menus, fallback `ui.PlainShell` window and panel lifecycle. |
| `source/components.go` | Fixed dark-blue palette, `neohmTheme` for `nsgo/ui`, glass surface helper, shared `pageFrame` (`Scroll.EdgeEffects` + `EdgeBar`) and `scrollContent`. |
| `source/panel.go` | Panel root view, global shortcuts, page routing, shared headers and the air conditioner controls page. |
| `source/home.go` | Home tiles grouped by area, pinned tiles, folding areas, live `base/dragdrop` reordering and setup/empty placeholders. |
| `source/tiles.go` | Mapping Home Assistant domains and states to tile icon, color, active state and status text. |
| `source/device.go` | Generic device page: vector scene, main readout, level slider, light colors and bottom action tiles. |
| `source/controls.go` | Shared device controls built with `nsgo/ui` and `nsgo/base`: power button, readout, slider with stops and bottom tiles. |
| `source/colors.go` | Light color-temperature and hue swatches plus custom color picker popover. |
| `source/scenes.go` | Animated vector device drawings on `core.Canvas`, honoring reduced-motion preferences. |
| `source/settings.go` | Settings page using `ui.FormSection` and `ui.FormRow` for language, launch at login, connection, updates and quit. |
| `source/update.go` | In-app updates via `nsgo/updater`: daily checks, notifications, download/install progress and Markdown release notes. |
| `source/config.go` | Loading and atomically saving `~/.neohm/config.yaml`. |
| `source/internal/ha/` | REST and WebSocket clients, domain semantics, quick switches, levels, light colors, tile arrangement (`ha.Arrange`) and climate parsing. |
| `source/locales/` | YAML catalogs (`<tag>.yaml`) with ICU `select` patterns, Korean dependency supplies for NSGo packages (`desktop`, `ui`, `base/textview`, `mobile`), and generated `catalog_gen.go` from `go tool nsgo i18n`. |
| `source/icons/` | Icon Composer `AppIcon.icon` (`icon.apple`) and flattened `AppIcon.png` (`icon.png`), plus unused alternatives `AppIcon-1.icon` and `AppIcon-2.icon`. |
| `website/` | Static React and Vite landing page in five languages, deployed independently to GitHub Pages. |
| `.github/workflows/website.yml` | Builds `website/` with Bun and deploys it to GitHub Pages. |
| `.github/workflows/release.yml` | On a `v*` tag, verifies `source/nsgo.yaml`, `changelog.d/` and `CHANGELOG.md`, builds macOS, Windows and Linux packages, merges and signs `nsgo-update.yaml`, and publishes the GitHub release. |

## Boundaries

- Present the app from `desktop.NewTray` and `desktop.OpenPanel`: clicking the icon toggles the panel, which hides on blur. Linux tray menus include Open Panel, and when the tray icon is unavailable the app falls back to a `ui.PlainShell` window.
- Keep Settings a page inside the panel, never a separate window. The fallback desktop window hosts the same panel pages and quits when closed.
- Build each page with `pageFrame` and `scrollContent` so content scrolls beneath the floating header and blurs softly via `Scroll.EdgeEffects` and `EdgeBar`.
- Use `nsgo/ui` semantic components (`FormSection`, `FormRow`, `Button`, `IconButton`, `Menu`, `Switch`, `Spinner`) styled by `neohmTheme`. Reserve `nsgo/base` and `core.Canvas` for NeoHM-specific remote controls and scenes.
- Open the panel on Home, or on Settings until Home Assistant is configured. Hiding the panel resets navigation and Home scroll position.
- Run network I/O off the UI thread and apply results through `core.Scope.Post`. View builders never start background work.
- Keep the access token in `~/.neohm/config.yaml` with user-only permissions rather than the system keychain.
- Read launch-at-login state from the system via `desktop.LaunchAtLogin` each time Settings opens instead of saving it in config.
- Persist explicit language choices in `config.yaml` and call `SetLocale` on launch and change; an empty value follows the system locale. A reactive effect relabels menus, tray tooltip and window title on locale changes.
- Apply local control changes immediately as optimistic holds and keep them over in-flight polls until Home Assistant confirms them or the settle window expires.
- Keep Home Assistant domain, state and service semantics in `internal/ha`, and presentation in the `main` package.
- Treat WebSocket registries as optional: without them, Home still shows controllable devices ungrouped.
- Check for updates via `nsgo/updater` from Settings or daily unless Settings disables automatic checks, notifying once per new version. Signed updates require `NSGO_UPDATES_KEY` matching `updates.key` in `source/nsgo.yaml`.
- Keep `website/` independent from the Go app build; CI deploys it to GitHub Pages on its own.

## Core flows

**Polling.** One goroutine polls Home Assistant every 3 seconds while the panel or fallback window is open: all entities on Home or a device page, or only the active air conditioner on the climate page. Polling pauses while hidden; opening, navigating or connecting wakes it immediately.

**Arranging Home.** Device, area and hidden-entity metadata come from the WebSocket registries, fetched once per connection and refreshed every five minutes. `ha.Arrange` groups devices by area and applies the user's saved area order, tile order, collapsed areas and pinned tiles.

**Reordering.** `base/dragdrop` moves areas, tiles and pinned items live while dragging. Dropping on Home saves the new order; pressing Escape or dropping outside restores the order from before the drag.

**Control.** Tile switches, header power buttons and clickable device scenes send domain service calls immediately. Sliders and the custom color picker debounce until the control rests, while preset swatches send immediately; pending air conditioner target temperatures flush before switching units.

## Data and state

`~/.neohm/config.yaml` stores the Home Assistant address, access token, explicit language, manual-updates flag, last opened air conditioner, area and tile orders, collapsed areas and pinned entities. Each save writes atomically with user-only permissions. Device states and registries stay in memory and reload after launch.

## Verification

Unit tests in `source/internal/ha` cover REST and WebSocket clients, domain semantics and tile arrangement. Headless UI tests in `source/` drive pages through `nsgotest` without opening a window (`go test ./...`), and `go tool nsgo test -target macos` runs native macOS UI tests.

Setting `HA_SNAPSHOT_DIR=<dir>` with `go tool nsgo test -target macos -run Snapshot .` renders each page, popover and tray icon to PNG for review. `go tool nsgo check` validates `nsgo.yaml`, catalogs and targets, and `go tool nsgo dev -lang <tag>` previews another locale live.

Tray placement, blur, system menus, notifications, live Home Assistant control and signed in-place updates need manual review in a desktop session on each target OS. From `website/`, `bun run build` type-checks and bundles the landing page.
