[English](README.md) | 简体中文

<div align="center">

<img src="https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/archo_ponder.gif" width="200" alt="RimArcho 的看板娘 Archo，蜡笔画风">

# RimArcho

**不只管当前列表的 RimWorld 启动器和 Mod 管理器。**<br>
游戏版本、周目、存档一键切换。出了错，AI 自己启动游戏找到元凶，不用再花几个小时对半拆 Mod 列表。

[![最新版本](https://img.shields.io/github/v/release/ToumanLin/RimArcho?label=release&color=a5b4fc)](https://github.com/ToumanLin/RimArcho/releases/latest)
[![下载量](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FToumanLin%2FRimArcho%2Fbadges%2Fdownloads.json&label=%E4%B8%8B%E8%BD%BD%E9%87%8F)](https://github.com/ToumanLin/RimArcho/releases)
[![许可证：MIT](https://img.shields.io/github/license/ToumanLin/RimArcho?color=blue)](LICENSE)
[![Go 版本](https://img.shields.io/github/go-mod/go-version/ToumanLin/RimArcho?logo=go)](go.mod)
<br>
[![平台：Windows | Linux | macOS（实验性）](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS%20(experimental)-0078d4)](#安装)
[![RimWorld 1.6 (实验性) | 1.7](https://img.shields.io/badge/RimWorld-1.6%20%7C%201.7-c8a24a)](https://rimworldgame.com/)
[![语言：English | 简体中文 | 繁體中文 | 日本語 | Русский | 한국어](https://img.shields.io/badge/languages-English%20%7C%20%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87%20%7C%20%E7%B9%81%E9%AB%94%E4%B8%AD%E6%96%87%20%7C%20%E6%97%A5%E6%9C%AC%E8%AA%9E%20%7C%20%D0%A0%D1%83%D1%81%D1%81%D0%BA%D0%B8%D0%B9%20%7C%20%ED%95%9C%EA%B5%AD%EC%96%B4-555)](internal/l10ndata/locale)
[![MCP：55 个工具](https://img.shields.io/badge/MCP-55%20tools-7c6cf0)](#ai-agent)
[![Discord](https://img.shields.io/badge/Discord-join-5865f2?logo=discord&logoColor=white)](https://discord.gg/HF2GVyurQs)

[下载](https://github.com/ToumanLin/RimArcho/releases/latest) ·
[用户指南](UserGuide/user-guide.zh-CN.md) ·
[更新日志](CHANGELOG.md) ·
[Discord](https://discord.gg/HF2GVyurQs)

</div>

![RimArcho 的启动页：选游戏、选列表、启动](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/01-home.webp)

我玩 RimWorld 有 1600 小时了，太多个晚上花在了整理 Mod、反复启动和排查报错上。RimArcho 就是为了把这些时间还给你。它免费、开源。

## 它有什么不一样

排序、启动，哪个 Mod 管理器都会。RimArcho 还会看你的 Mod、存档和游戏里面有什么，在你等完加载画面**之前**就告诉你。

### 检查 Mod 的代码有没有危险

RimArcho 会读每个 Mod 的 DLL，但不运行它们。如果一个 Mod 同时具备恶意 Mod 常用的几种能力，它会提醒你：下载文件再运行、读取保存的登录信息再发出去、在内存里解开隐藏的程序。已确认的恶意 Mod 有一份带签名的名单，会自动更新。遇到可疑 Mod，请务必点击**举报可疑 Mod**：我正在积极收集病毒样本，你的举报会让社区更好。

![一个能下载文件并启动程序的 Mod，以及在它代码里找到的调用](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/10-security.webp)

### 启动前就知道能不能跑

**诊断 › 检查**会像游戏一样合并 Def、模拟 XML 补丁，从 DLL 里读出 Harmony 补丁，检查前置和加载顺序，还会估算内存和显存够不够。哪些问题算严重，依据的是玩家分享的 **45,700 份报错日志**，每周还在增加。游戏出错以后，它会把日志归类，指出每个报错背后是哪个 Mod。

![诊断 › 检查：会让游戏出错的、值得了解的，以及上次运行的报错](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/02-can-it-run.webp)

### 看得到存档里有什么

看殖民地、存档用了哪些 Mod、每个 Mod 在里面留下了什么。想删掉一个 Mod 之前，RimArcho 会告诉你存档应该还能不能加载、会丢什么，比如“3 个殖民者、1 个派系、3 件物品”。

![一个存档：用当前列表能不能载入，以及它需要哪些 Mod](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/03-saves.webp)

### 找出拖慢游戏的 Mod

**游戏性能**会在后台运行你的存档，告诉你时间花在了哪里：每个 Mod 占多少、卡顿、垃圾回收和加载时间。需要 RimWorld 1.7。

![游戏性能：达到的速度、帧耗时，以及每个 Mod 占用的时间](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/11-performance.webp)

### 不进游戏就能改 Mod 选项

直接在 RimArcho 里改 Mod 的设置，一键记录所有 Mod 的设置窗口，每个周目还能各用一套选项。

![Mod 选项：在 RimArcho 里改一个 Mod 自己的设置窗口](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/12-mod-options.webp)

### 多个列表、多个游戏，共用一套 Mod

每个周目一份列表，随时能回到以前的版本。RimWorld 1.6 和 1.7 可以装在一起，共用下载好的 Mod，一次玩一个。**整合包**会把列表和 Mod 文件一起固定下来，工坊更新也弄不坏你的长期殖民地。

![全部列表：上次什么时候玩、适用的游戏版本、预计占用的内存](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/15-lists.webp)

### 这些事，你的 AI 也能做

接上 Claude、Codex 或其他 agent，直接问“这个报错是哪个 Mod 引起的？”或者“给所有武器 Mod 打上标签”。它甚至能自己启动游戏，验证修好了没有。[下面有说明](#ai-agent)。

**而且很轻：** 6574 份 Mod、启用 601 个时，空闲内存约 100 MB。

## 安装

| 系统 | 从 [Releases](https://github.com/ToumanLin/RimArcho/releases/latest) 下载 | 然后 |
|---|---|---|
| **Windows** 10、11 | `archo-<版本号>-windows-amd64.zip`（[蓝奏云](https://rimarcho.lanzn.com/b01i608qja)，密码 `ctot`） | 解压到单独的文件夹，打开 `RimArcho.exe`。 |
| **Linux** x86-64 | `RimArcho-<版本号>-x86_64.AppImage` | `chmod +x` 之后打开。 |
| **macOS** 13+，Apple 芯片（实验性） | `archo-<版本号>-darwin-arm64.zip` | 把 `RimArcho.app` 移到“应用程序”，第一次用右键 ›“打开”。 |

支持 RimWorld 1.6 和 1.7，Steam 版和无 DRM 版都可以。首次运行向导会找到你的游戏，也能从 RimSort、RimCrow、RimPy 或 RimStack 带来你的列表，不会改动它们的文件。除了 AppImage 和 Nix 版，RimArcho 都会自己更新。

遇到“Windows 已保护你的电脑”，或者打不开？见[常见问题](UserGuide/faq.zh-CN.md)。

<details>
<summary><b>Linux 压缩包、Nix、macOS 说明、从源码构建</b></summary>

**Linux 压缩包**（只用终端，或系统里已经有 WebKitGTK）：解压 `archo-<版本号>-linux-amd64.tar.gz`，运行 `./archo`（终端界面，不用另装东西）或 `./rimarcho`（窗口，需要 GTK 3 和 WebKitGTK 4.1：Ubuntu 22.04、Debian 12、Fedora 40 或更新）。在 Ubuntu 24.04、Debian 13、Fedora 39 或更新的系统上，贴图优化会下载 todds；更老的系统需要 `PATH` 上有原生的 `todds`。能找到原生、Proton 和 Flatpak 版 Steam 的游戏。要显示中日韩文字，请装一个 CJK 字体，比如 Noto Sans CJK。

**Nix：** `nix run github:ToumanLin/RimArcho` 打开窗口，`nix run github:ToumanLin/RimArcho#archo` 打开终端界面。不含 Archo Monitor：把 `RIMARCHO_MONITOR` 设为一个 Monitor 文件夹。

**macOS：** 应用没有经过 Apple 公证。右键 ›“打开”仍被拒绝时，运行一次 `xattr -dr com.apple.quarantine /Applications/RimArcho.app`。

**从源码构建**（Go 1.27 或更新）：`go build -o archo.exe ./cmd/archo`，或 `pwsh scripts/release.ps1 -Version x.y.z` 生成发布 zip。设计文档在 [docs/](docs/README.md)（英文）。

**可选：** [ilspycmd](https://github.com/icsharpcode/ILSpy)（需要 .NET SDK），用于读取 Mod 的 C# 代码。

</details>

## AI agent

不用 AI，RimArcho 的功能也一样完整。想用的话，有两种接法：

- **在窗口里：** 设置 › 工具 › AI 客户端（MCP）›**复制 MCP 配置**，粘贴到你的 AI 应用里。
- **让 agent 自己来：** 把这份 README 发给它。

![设置 › 工具：复制 MCP 配置](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/zh/16-mcp-config.webp)

<details>
<summary><b>给 agent 看的：怎么配置</b></summary>

1. 找到 `archo`（Windows 是 `RimArcho.exe` 旁边的 `archo.exe`；macOS 是 `RimArcho.app/Contents/MacOS/archo`）。没装 RimArcho 的话，先征得玩家同意，再从 [Releases](https://github.com/ToumanLin/RimArcho/releases/latest) 下载，并用 `.sha256` 校验。
2. 运行 `archo status`。还没有配置游戏时：`archo env detect`，再 `archo env add main --detected` 和 `archo scan`。
3. 运行 `archo mcp config`，它会给出每个客户端的准确配置。Claude Code 是：`claude mcp add rimarcho -- <archo 的路径> mcp --tools grouped`。
4. 接上后你会看到三个工具：`catalog` 按组列出其余 55 个，`run_read` 运行只读的，`run_change` 运行会改动东西的。先运行 `run_read {"tool":"status"}`；遇到报错，运行 `run_read {"tool":"guide","args":{"topic":"diagnose"}}`。
5. 对列表的改动可以撤销，保存或启动列表时才会写进游戏。要写文件、启动游戏或删除东西之前，先问玩家。

全部选项、客户端和命令见[命令行与 AI agent](UserGuide/command-line.zh-CN.md)。要写小型测试 Mod 并在游戏里运行，用 [RimWorld Probe 技能](skills/rimworld-probe/SKILL.md)。

</details>

**真的有用吗？** 我用五种方式弄坏一个装了 35 个 Mod 的真实游戏，让同一个模型来修，每种三次。有 RimArcho 时 **15 次全部修好**；没有时修好 10 次，用的 token 还更多。[测试详情](UserGuide/command-line.zh-CN.md#排错实测)

## Archo Monitor

<img src="https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/release-post/workshop-preview.gif" width="320" align="right" alt="Archo Monitor 预览：Archo 盯着日志，找出报错背后的 Mod">

RimArcho 自带的小型配套 Mod。它会记下游戏日志里没有的信息，比如报错时正在运行哪个 Mod 的代码，也负责测量性能。它不改变玩法，没有联网代码，随时可以加入或移除。支持 RimWorld 1.5 到 1.7，需要 Harmony。

<br clear="right">

## 隐私与安全

- 列表的改动，保存或启动时才写进游戏；Mod 选项改了就写。列表改动可以撤销，删掉的 Mod 和存档进回收站。
- 不会自己发送崩溃报告。每天一次的小型使用计数，发送前会先问你，开着才会发。
- 密码不会被保存、写进日志或放进报告。

RimArcho 写哪些文件、连哪些地址、每个开关在哪里：[隐私与安全](docs/privacy.zh-CN.md)。

## 代码签名政策（Code signing policy）

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).（免费代码签名由 SignPath.io 提供，证书由 SignPath Foundation 颁发。）

<details>
<summary><b>谁来构建、批准和签名</b></summary>

- Windows 版由 GitHub Actions 从本仓库构建（[`windows-release`](.github/workflows/ci.yml)），只有这些构建会送去签名，每个版本都要人工批准后才签名。签名的是 `archo.exe`、`RimArcho.exe` 和 Archo Monitor 的 `ArchoMonitor.dll`，发布者显示为 SignPath Foundation。签名配置好之前的版本没有签名。
- 提交者和审核者（Committers and reviewers）：[ToumanLin](https://github.com/ToumanLin)
- 批准者（Approvers）：[ToumanLin](https://github.com/ToumanLin)
- 隐私：见[哪些内容会联网](docs/privacy.zh-CN.md#哪些内容会联网)。除了那里列出的自动联网项目（每项都写了怎么关闭），本程序不会向其他网络系统传输任何信息，除非使用者或安装、运行它的人明确要求。

</details>

## 帮助和链接

[用户指南](UserGuide/user-guide.zh-CN.md) · [常见问题](UserGuide/faq.zh-CN.md) · [更新日志](CHANGELOG.md) · [Discord](https://discord.gg/HF2GVyurQs) · [Issues](https://github.com/ToumanLin/RimArcho/issues)

如果 RimArcho 帮你省下了一个晚上，欢迎在 GitHub 点个 Star，让更多玩家看到它。谢谢！

## 许可证

[MIT](LICENSE) © Touman Lin。RimArcho 是玩家制作的工具，与 Ludeon Studios 无关。

让 1.7 测试运行不连 Steam 的启动钩子改编自 [RimWorld-AutoTest-Harness](https://github.com/xyzf2023/RimWorld-AutoTest-Harness)（MIT；其许可声明在 `internal/gametest/testhook`）。
