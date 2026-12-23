[English](faq.md) | 简体中文

# 常见问题

<details>
<summary><b>Windows 提示“Windows 已保护你的电脑”。</b></summary>

这个版本没有代码签名（见[代码签名政策](../README.zh-CN.md#代码签名政策code-signing-policy)）。选“更多信息”，再选“仍要运行”。你可以用 `.sha256` 文件核对下载，或自己从源码构建。
</details>

<details>
<summary><b>RimArcho.exe 打不开：提示“没有权限”，用管理员运行也不行。</b></summary>

RimArcho 不需要任何特殊权限，也从不需要管理员权限。刚下载的、没有代码签名的程序被拦下时，Windows 或杀毒软件会提示“Windows 无法访问指定设备、路径或文件。你可能没有适当的权限访问该项目”，用管理员运行也绕不过去。按顺序试：

1. **先解压 ZIP。** 不要在压缩包窗口里直接运行 exe。解压前右键 ZIP，选“属性”，勾选“解除锁定”（如果有），点“确定”。解压到普通目录，比如 `D:\Games\RimArcho`，不要放进 `Program Files`。
2. **杀毒软件。** 如果杀毒软件隔离或拦截了 `RimArcho.exe` 或 `archo.exe`，把它们恢复，并把 RimArcho 目录加入信任。想确认文件没被改过，可以先用 `.sha256` 文件核对 ZIP。
3. **智能应用控制**（Windows 11：设置 › 隐私和安全性 › Windows 安全中心 › 应用和浏览器控制）。开启时它会拦下所有没有签名的程序，且无法单独放行；关掉后不重置系统就开不回来。我正在申请免费的代码签名来解决这个问题；在那之前，开着它就无法运行 RimArcho。

还是打不开？把完整提示（最好截图）和 Windows 版本发到 [GitHub issues](https://github.com/ToumanLin/RimArcho/issues) 或 Discord。
</details>

<details>
<summary><b>需要放弃 RimSort、RimCrow、RimPy 或 RimStack 吗？</b></summary>

不需要。首次运行向导（以及 `archo import`）会读取它们的列表、规则和数据，在改动任何东西之前先展示会导入什么。RimArcho 从不写入它们的文件。
</details>

<details>
<summary><b>会弄坏我的存档或 Mod 列表吗？</b></summary>

保存或启动列表之前，什么都不会写入游戏；每次编辑都能从列表历史里撤销。能不能跑会告诉你，上次的存档在你要玩的列表下还能不能加载。
</details>

<details>
<summary><b>能同时装 RimWorld 1.6 和 1.7 吗？</b></summary>

能。把每个安装添加为单独的游戏配置（或用 SteamCMD 下载另一个版本）；它们共用一套下载好的 Mod，各自有自己的列表。
</details>

<details>
<summary><b>一定要用 AI 吗？</b></summary>

不用。所有功能都不需要 AI。MCP 是给想让 agent 帮忙诊断和修复 Mod 列表的玩家准备的。
</details>

<details>
<summary><b>我的列表里为什么多了一个 Archo Monitor？</b></summary>

它是 RimArcho 的游戏内辅助 Mod（见 [Archo Monitor](../README.zh-CN.md#archo-monitor)），为报错记录证据，不改动游戏里的任何东西。设置 › 游戏日志 › “自动把 Archo Monitor 加进列表”可以关闭自动加入，你也可以从任何列表里移除它。
</details>

<details>
<summary><b>我的文件在哪里？</b></summary>

| 内容 | 位置 |
|---|---|
| RimArcho 数据 | `%APPDATA%\RimArcho\`（数据库、列表历史、反编译缓存） |
| 托管目录 | `%LOCALAPPDATA%\RimArcho\`（SteamCMD、工具、下载的 Mod；可以移动） |
| 它写入的游戏文件 | `<用户数据>\Config\ModsConfig.xml`，只在保存或启动时写入；旁边会留一份备份 |
</details>
