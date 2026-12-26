<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <img src="../../.github/banner/zh-light.webp" alt="NeoHM：在菜单栏或托盘里控制 Home Assistant 的每台设备" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://github.com/oneo-dev/neohm/releases/latest"><img alt="版本" src="https://img.shields.io/github/v/release/oneo-dev/neohm?label=%E7%89%88%E6%9C%AC"></a>
  <a href="https://oneo-dev.github.io/neohm/"><img alt="官网" src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-NeoHM-0969da"></a>
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/%E8%AE%B8%E5%8F%AF%E8%AF%81-MIT-blue"></a>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="博客" src="https://img.shields.io/badge/%E5%8D%9A%E5%AE%A2-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub 赞助" src="https://img.shields.io/badge/GitHub%20%E8%B5%9E%E5%8A%A9-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  NeoHM 让你在 macOS 菜单栏或 Windows、Linux 托盘里控制 Home Assistant 的设备，并为空调提供完整的控制界面。它用 Go 编写，基于 <a href="https://nsgo.dev">NSGo</a> 构建。
</p>

<p align="center">
  <img src="../../website/src/assets/screens/zh-Hans/home.webp" alt="按房间分组的设备" width="360">
  <img src="../../website/src/assets/screens/zh-Hans/panel.webp" alt="空调控制界面" width="360">
</p>

## 功能

- 每台设备都是所在房间里的一个方块，开启时会亮起。
- 点击方块开关设备，或打开设备页面调光、调色、调节位置、上锁或启动。
- 调节空调的温度、模式、风速、风向、节能模式和睡眠，以空调支持的功能为准。
- 把常用设备置顶，拖动房间和方块排序，折叠暂时不看的房间。
- 界面支持英文、简体中文、繁体中文、日文和韩文。

## 安装

从 [Releases](https://github.com/oneo-dev/neohm/releases/latest) 下载 NeoHM。你的电脑需要能访问到 Home Assistant。

### macOS

需要 macOS 13 或更高版本。打开 `.dmg`，把 NeoHM 拖到“应用程序”文件夹。NeoHM 没有经过 Apple 公证，首次启动前请在终端中放行：

```sh
xattr -dr com.apple.quarantine /Applications/NeoHM.app
```

### Windows

运行与处理器对应的安装程序 `.exe`（x64 或 ARM64）。安装程序没有签名，SmartScreen 弹出警告时，点击**更多信息**，再点击**仍要运行**。

### Linux

为当前用户安装 NeoHM：

```sh
curl -fsSL https://github.com/oneo-dev/neohm/releases/latest/download/install.sh | sh
```

Releases 中也有可自行安装的软件包。`.deb` 等安装到系统的软件包不会自行更新。GNOME 上的托盘图标需要 AppIndicator 扩展，没有时 NeoHM 会以窗口打开。

### 更新

NeoHM 每天检查一次新版本并通知你，在设置的**更新**中即可安装。

## 快速开始

1. 在 Home Assistant 中打开个人资料页，创建一个**长期访问令牌**。
2. 启动 NeoHM。首次启动会直接打开设置，之后点击菜单栏或托盘中的图标打开面板。
3. 填写令牌和 Home Assistant 地址（例如 `http://homeassistant.local:8123`），然后点击**连接**。
4. 关闭设置。点击方块开关设备，点击方块上的箭头打开设备页面。

## 参与贡献

NeoHM 只在少数几类设备上试用过，测试你的设备就是最大的帮助。如果有设备缺失、显示不对或操作异常，请[提交 Issue](https://github.com/oneo-dev/neohm/issues)，并附上：

- 设备的类型、品牌和型号，以及它使用的 Home Assistant 集成；
- 它的状态和属性，从 Home Assistant 的**开发者工具 → 状态**中复制；
- 你的操作、预期结果和 NeoHM 实际显示的内容，并附上截图。

也欢迎告诉我们哪些设备工作正常。

## 开发

构建需要 Go 1.27 或更高版本。在 `source/` 中运行 Go 和 NSGo 命令：

```sh
cd source
go tool nsgo dev                  # run with live reload
go tool nsgo check                # validate config, catalogs and targets
go test ./...                     # headless tests; never opens a window
go tool nsgo test -target macos   # native macOS UI tests
go tool nsgo i18n                 # regenerate locales/catalog_gen.go from locales/*.yaml
go tool nsgo build                # this system's app and installer in ../dist
```

修改代码前请阅读 [ARCHITECTURE.md](../../ARCHITECTURE.md)，协作规则见 [AGENTS.md](../../AGENTS.md)。

### 官网

官网使用 [Bun](https://bun.sh) 构建。向 `main` 推送 `website/` 中的改动后，会自动部署到 GitHub Pages。

```sh
cd website
bun install       # once
bun run dev       # local preview
bun run build     # static site in dist
```

### 发布

推送版本标签后，GitHub Actions 会构建并发布 Release，说明取自 [CHANGELOG.md](../../CHANGELOG.md)：

1. 修改 `source/nsgo.yaml` 中的 `version`。
2. 用 `changelog.d/` 的内容重写 [CHANGELOG.md](../../CHANGELOG.md)，标题为 `## [<version>] - <date>`，并删除已收录的片段。
3. 提交后执行 `git tag v<version>` 和 `git push origin v<version>`。

更新由 `NSGO_UPDATES_KEY` 密钥签名，已安装的应用不接受其他密钥。请在仓库之外保留一份副本。

## 许可证

采用 [MIT](../../LICENSE) 许可证 © 2026 ONEO。
