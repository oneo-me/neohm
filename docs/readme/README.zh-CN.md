<p align="center">
  <img src="../../source/icons/AppIcon.png" alt="NeoHM" width="128">
</p>

<h1 align="center">NeoHM</h1>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="https://github.com/oneo-me"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-oneo--me-181717?logo=github&logoColor=white"></a>
  <a href="https://oneo.me"><img alt="博客" src="https://img.shields.io/badge/%E5%8D%9A%E5%AE%A2-oneo.me-0969da"></a>
  <a href="https://x.com/oneo666"><img alt="X" src="https://img.shields.io/badge/X-%40oneo666-000000?logo=x&logoColor=white"></a>
  <a href="https://github.com/sponsors/oneo-me"><img alt="GitHub 赞助" src="https://img.shields.io/badge/GitHub%20%E8%B5%9E%E5%8A%A9-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  NeoHM 是 macOS 上的菜单栏应用，也是 Windows 和 Linux 上的托盘应用，用来控制 Home Assistant 中的设备，并为空调提供完整的控制界面。它用 Go 编写，基于 <a href="https://nsgo.dev">NSGo</a> 构建。
</p>

<p align="center">
  <img src="../screenshots/home.jpg" alt="NeoHM 按房间显示设备">
</p>

## 功能

- 按房间以方块显示设备，设备开启时方块会亮起，并可把常用设备置顶到房间上方。
- 在方块上开关灯、插座、风扇和窗帘，并在设备页面中调光、调色、调节位置、锁门或启动设备。
- 控制空调的电源、温度、模式、风速、风向、节能模式和睡眠，以每台空调支持的功能为准。
- 拖动房间和方块调整位置，折叠房间，并保留这些排列。
- 以英文、简体中文、繁体中文、日文或韩文显示界面。

## 安装

NeoHM 需要一个这台电脑能访问到的 Home Assistant。从 [Releases](https://github.com/oneo-me/neohm/releases/latest) 下载最新版本：

- **macOS 13 或更高版本**：打开 `.dmg`，把 NeoHM 拖到“应用程序”文件夹。NeoHM 没有经过 Apple 公证，macOS 会阻止它首次启动。在终端中允许一次：

  ```sh
  xattr -dr com.apple.quarantine /Applications/NeoHM.app
  ```

- **Windows**：运行 `-windows-x64-setup.exe` 安装程序，ARM 设备请用 `-windows-arm64-setup.exe`。NeoHM 没有签名，SmartScreen 会在首次启动前警告：点击**更多信息**，再点击**仍要运行**。
- **Linux**：用下面的命令为当前用户安装。Releases 页面也提供 `.deb`、`.pkg.tar.gz` 和 `.AppImage` 软件包；系统软件包不会自行更新。

  ```sh
  curl -fsSL https://github.com/oneo-me/neohm/releases/latest/download/install.sh | sh
  ```

之后的版本在设置中安装：NeoHM 每天检查一次，有新版本时会通知你；也可以在“更新”下点击**检查更新**，再点击**安装并重新启动**。NeoHM 只能在它可写入的位置自行更新：macOS 上的“应用程序”文件夹，或安装程序和 `install.sh` 安装到的位置。

## 快速开始

1. 在 Home Assistant 中打开个人资料页，创建一个**长期访问令牌**。
2. 启动 NeoHM。完成 Home Assistant 配置之前，面板会直接打开设置；之后可以从面板的齿轮按钮或用 ⌘,（Windows 和 Linux 上为 Ctrl+,）打开设置。
3. 填写地址（例如 `http://homeassistant.local:8123`）和令牌，然后点击**连接**。
4. 关闭设置即可看到你的设备。点击方块可以开关设备，点击它的箭头可以打开设备的页面。

## 参与开发

NeoHM 只在少数几类设备上试用过，因此测试你的设备是最有用的帮助。安装后逐个打开你的设备，如果有设备显示或操作不正确，或者某类设备缺失，请[提交 Issue](https://github.com/oneo-me/neohm/issues)，并附上：

1. 设备类型、品牌和型号，以及它使用的 Home Assistant 集成。
2. 它的实体状态和属性，从 Home Assistant 的**开发者工具 → 状态**中复制。
3. 你的操作、预期的结果和 NeoHM 实际显示的内容，并附上截图。

也欢迎提交 Issue 告诉我们某类设备工作正常。如果想自己修改代码，请从[开发](#开发)开始。

## 开发

Go 模块和 NSGo 打包配置（`source/nsgo.yaml`）都在 `source/` 中，构建需要 Go 1.27 或更高版本。请在该目录下运行 Go 和 NSGo 命令：

```sh
cd source
go tool nsgo dev                  # run with live reload
go tool nsgo check                # validate config, catalogs and targets
go test ./...                     # headless tests; never opens a window
go tool nsgo test -target macos   # native macOS UI tests
go tool nsgo i18n                 # regenerate locales/catalog_gen.go from locales/*.yaml
go tool nsgo build                # this system's app and installer in ../dist
```

### 发布

推送 `v<版本>` 标签后，GitHub Actions 会构建 macOS、Windows 和 Linux 版应用，并连同更新一起发布为 Release，说明取自 [CHANGELOG.md](../../CHANGELOG.md)：

1. 修改 `source/nsgo.yaml` 中的 `version`。
2. 从 `changelog.d/` 重写 [CHANGELOG.md](../../CHANGELOG.md) 为 `## [<版本>] - <日期>`，并删除已收录的片段文件。
3. 提交后执行 `git tag v<版本>` 和 `git push origin v<版本>`。

工作流用 `NSGO_UPDATES_KEY` 密钥签名更新，它的公钥就是 `source/nsgo.yaml` 中的 `updates.key`。已安装的应用只接受用这把密钥签名的更新，请在仓库之外保留一份副本。

### 官网

官网是 `website/` 中的 React + Vite 应用，使用 [Bun](https://bun.sh) 构建，请在该目录下运行命令：

```sh
cd website
bun install       # once
bun run dev       # local preview
bun run build     # static site in dist
```

推送到 `main` 且改动 `website/` 时，会通过 Actions 发布到 GitHub Pages。首次使用前，请在 Settings → Pages 中将 Source 设为 **GitHub Actions**。

代码布局见 [ARCHITECTURE.md](../../ARCHITECTURE.md)，协作规则见 [AGENTS.md](../../AGENTS.md)。

## 许可证

采用 [MIT](../../LICENSE) 协议 © 2026 ONEO。
