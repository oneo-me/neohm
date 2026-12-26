# NeoHM architecture

NeoHM shows and controls the devices of one Home Assistant instance from a panel anchored to the menu bar or tray icon. It is a single Go module under `source/`, built on NSGo. The `main` package owns the app and its interface, and `internal/ha` owns everything Home Assistant.

## Code map

| Path | Responsibility |
| --- | --- |
| `source/main.go`, `app.go`, `tray.go` | Lifecycle, application state, polling, service calls, tray, panel and fallback window |
| `source/panel.go`, `home.go`, `device.go`, `settings.go` | The panel's pages and the routing between them; `panel.go` also holds the air conditioner page |
| `source/components.go`, `controls.go`, `colors.go`, `scenes.go` | Theme, page frame, remote controls, color picker and animated device drawings |
| `source/tiles.go` | How a device's domain and state look: icon, color and status text |
| `source/update.go` | In-app updates on `nsgo/updater` |
| `source/config.go` | Loading and saving the user's preferences |
| `source/internal/ha/` | REST and WebSocket clients, device semantics and Home's arrangement |
| `source/locales/` | YAML catalogs and the Go code generated from them |
| `source/icons/` | App icon as an Icon Composer project and a PNG; `AppIcon-1` and `AppIcon-2` are unused alternatives |
| `source/nsgo.yaml` | App identity, packaging, update key and build targets |
| `website/` | Landing page, a React and Vite app independent of the Go build |
| `.github/workflows/` | Release builds on a version tag, and the website's deployment |

## Boundaries

### Home Assistant

- Keep domain, state and service semantics in `internal/ha`, and presentation in `main`. A new kind of device usually needs both: its actions in `internal/ha`, its look in `tiles.go`.
- Treat the WebSocket registries as optional. Without them Home still shows every controllable device, ungrouped.
- Run network calls off the UI thread and hand results back through `core.Scope.Post`. Application state belongs to the UI thread, and view builders never start background work.

### Interface

- Keep every page, Settings included, inside the panel. When no tray icon is available, a regular window hosts the same pages, and closing it quits the app.
- Build pages from `nsgo/ui` components styled by `neohmTheme`. Reserve `nsgo/base` and `core.Canvas` for remote controls and device scenes that `nsgo/ui` does not cover.
- Reset navigation and Home's scroll position when the panel hides, so it always opens on Home, or on Settings until Home Assistant is set up.

### System and releases

- Read the launch-at-login state from the system each time Settings opens. The user can change it outside NeoHM, so a saved copy would go stale.
- Sign updates with the key whose public half is in `source/nsgo.yaml`. Installed apps reject any other, so replacing it cuts them off from updates.

## Core flows

**Polling.** One goroutine reads Home Assistant every few seconds while the panel or window is open, and nothing while it is closed. The air conditioner page reads only its own unit; every other page reads all devices. Opening, navigating and connecting trigger a read at once.

**Control.** A change shows immediately as an optimistic hold, and its service call follows in the background. The hold outlasts reads that began before the call settled, so a stale read never makes a control jump back. Sliders and the color picker wait for the input to rest before calling.

**Arranging Home.** `ha.Arrange` groups devices by area from the registries, which refresh far less often than states because they rarely change. The user's saved order, folded areas and pinned tiles then apply on top. Dragging rearranges tiles live, and only a drop on Home saves the new order.

**Releasing.** A version tag builds each platform separately, merges their update manifests into one signed manifest and publishes the GitHub release. It stops early if the tag, `source/nsgo.yaml` and `CHANGELOG.md` disagree or `changelog.d/` still holds fragments.

## Data and state

`~/.neohm/config.yaml` is the only persistent state NeoHM writes itself: the connection, preferences and Home's arrangement. It holds the access token in plain text, so saves must stay atomic and readable only by the user. Device states and registries live in memory and are read again after launch.

## Verification

| Check | Covers |
| --- | --- |
| `go test ./...` | Clients, device semantics and arrangement in `internal/ha`; pages driven without a window |
| `go tool nsgo test -target macos` | The same page tests in a native macOS window |
| `bun run build` in `website/` | The website's types and bundle |

To review the interface, render its pages to PNG from `source/`. Glass surfaces come out opaque white with `-offscreen`, or whenever macOS cannot composite the test window:

```sh
go tool nsgo test -target macos -env HA_SNAPSHOT_DIR=/tmp/neohm-snapshots -run Snapshot .
```

Tray placement, blur, system menus, notifications, control of real devices and in-place updates need manual review on each target system.
