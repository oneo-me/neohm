<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <img src=".github/banner/en-light.webp" alt="NeoHM: control Home Assistant from your menu bar or tray" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/oneo-dev/neohm/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/oneo-dev/neohm"></a>
  <a href="https://oneo-dev.github.io/neohm/"><img alt="Website" src="https://img.shields.io/badge/Website-NeoHM-0969da"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="Blog" src="https://img.shields.io/badge/Blog-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub Sponsors" src="https://img.shields.io/badge/GitHub%20Sponsors-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  NeoHM controls your Home Assistant devices from the macOS menu bar or the Windows and Linux tray, with full controls for air conditioners. It is built in Go with <a href="https://nsgo.dev">NSGo</a>.
</p>

<p align="center">
  <img src="website/src/assets/screens/en/home.webp" alt="Devices grouped by room" width="360">
  <img src="website/src/assets/screens/en/panel.webp" alt="Air conditioner controls" width="360">
</p>

## Features

- See every device as a tile in its room, lit while it is on.
- Switch a device from its tile, or open its page to dim, color, move, lock or start it.
- Set an air conditioner's temperature, mode, fan speed, airflow, Eco Mode and Sleep, as far as it supports them.
- Pin favorites to the top, drag rooms and tiles into order, and fold rooms away.
- Use it in English, Simplified Chinese, Traditional Chinese, Japanese or Korean.

## Install

Download NeoHM from [Releases](https://github.com/oneo-dev/neohm/releases/latest). Your computer must be able to reach your Home Assistant instance.

### macOS

NeoHM needs macOS 13 or later. Open the `.dmg` and drag NeoHM to Applications. It is not notarized by Apple, so allow its first launch in Terminal:

```sh
xattr -dr com.apple.quarantine /Applications/NeoHM.app
```

### Windows

Run the setup `.exe` for your processor, x64 or ARM64. The installer is not signed, so when SmartScreen warns, click **More info**, then **Run anyway**.

### Linux

Install NeoHM for your user:

```sh
curl -fsSL https://github.com/oneo-dev/neohm/releases/latest/download/install.sh | sh
```

Releases also has packages to install yourself. Those installed system-wide, such as `.deb`, do not update themselves. On GNOME, the tray icon needs the AppIndicator extension; without it, NeoHM opens in a window.

### Updates

NeoHM checks for a new version once a day and notifies you. Install it from **Updates** in Settings.

## Getting started

1. In Home Assistant, open your profile and create a **long-lived access token**.
2. Start NeoHM. It opens on Settings the first time, and later from its icon in the menu bar or tray.
3. Enter the token and your Home Assistant address, such as `http://homeassistant.local:8123`, then click **Connect**.
4. Close Settings. Click a tile to switch its device, or the tile's arrow to open its page.

## Contributing

NeoHM has been tried with only a few kinds of devices, so testing yours helps most. [Open an issue](https://github.com/oneo-dev/neohm/issues) for a device that is missing, looks wrong or misbehaves, and include:

- its kind, brand and model, and the Home Assistant integration it uses;
- its state and attributes, copied from **Developer tools → States** in Home Assistant;
- what you did, what you expected and what NeoHM showed, with a screenshot.

Reports that a device works are welcome too.

## Development

Building needs Go 1.27 or later. Run Go and NSGo commands from `source/`:

```sh
cd source
go tool nsgo dev                  # run with live reload
go tool nsgo check                # validate config, catalogs and targets
go test ./...                     # headless tests; never opens a window
go tool nsgo test -target macos   # native macOS UI tests
go tool nsgo i18n                 # regenerate locales/catalog_gen.go from locales/*.yaml
go tool nsgo build                # this system's app and installer in ../dist
```

Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code and [AGENTS.md](AGENTS.md) for the working rules.

### Website

The landing page needs [Bun](https://bun.sh). Pushing changes under `website/` to `main` deploys it to GitHub Pages.

```sh
cd website
bun install       # once
bun run dev       # local preview
bun run build     # static site in dist
```

### Releasing

Pushing a version tag builds and publishes the release on GitHub Actions, with notes from [CHANGELOG.md](CHANGELOG.md):

1. Set `version` in `source/nsgo.yaml`.
2. Rewrite [CHANGELOG.md](CHANGELOG.md) from `changelog.d/` under `## [<version>] - <date>` and delete the consumed fragments.
3. Commit, then run `git tag v<version>` and `git push origin v<version>`.

The `NSGO_UPDATES_KEY` secret signs updates, and installed apps accept no other key. Keep a copy of it outside the repository.

## License

[MIT](LICENSE) © 2026 ONEO.
