[English](command-line.md) | 简体中文

# 命令行与 AI agent

## 命令行首次运行

```
archo env detect                 # 找到游戏、用户数据目录和工坊目录
archo env add main --detected    # 把它们注册为游戏配置 "main"
archo scan                       # 读取所有 Mod 文件夹（之后是增量扫描）
archo status                     # 概览：Mod、列表、问题数量
archo problems                   # 有什么问题，最严重的在前
archo log                        # 归因最新的 Player.log
```

然后双击 `RimArcho.exe` 打开窗口，或运行 `archo` 打开终端界面。`archo help` 列出所有命令；`archo <命令> --help` 显示它的参数。


## 在终端使用创意工坊（Windows x64 实验功能）

支持 [RimArcho Steam 连接器（RSC）](../connector/README.md) 的发行版可匿名下载公开 Mod。Windows x64 默认首选 RSC，除非你选了 SteamCMD。联网使用 RSC 还需将代理设为 **系统** 并开启 **改善网络连接**。第一条命令只选择 RSC，后两条查看历史、检查已安装的 Steam 订阅。请换成自己的工坊 ID。在终端界面中按 `:`，省略 `archo`。

```text
archo config set workshop.engine connector
archo workshop history 2890901044
archo workshop verify 2890901044
```

检查托管下载请用 `archo subscribe workshop 2890901044 --verify`。修复会覆盖本地修改，不会升级。切换版本、备份和账号操作见[用户指南第 11 节](user-guide.zh-CN.md#11-更新与订阅)。


## 接入 agent（`archo mcp`）

`archo mcp` 通过 stdio 提供 RimArcho 的工具。下面的配置使用 `--tools grouped`：agent 一开始只看到三个小工具，`catalog` 按分组查找其他工具，`run_read` 运行只读的工具，`run_change` 运行会改动东西的工具。这样能用到全部功能，占用的上下文却少得多。只写 `archo mcp` 时列出诊断和修复 Mod 列表的核心工具，`--tools all` 列出全部工具；已有的配置照常可用。每个工具返回的内容和对应 CLI 命令的输出完全相同；只读工具标注 `readOnlyHint`；其他工具即使没有 `destructiveHint`，也可能写入文件。用 `--tools grouped` 时，请让 agent 在运行 `run_change` 前先问你。

**Claude Code**，在终端里：

```
claude mcp add rimarcho -- C:\Tools\RimArcho\archo.exe mcp --tools grouped
```

或写进项目的 `.mcp.json`：

```json
{
  "mcpServers": {
    "rimarcho": { "command": "C:\\Tools\\RimArcho\\archo.exe", "args": ["mcp", "--tools", "grouped"] }
  }
}
```

**Codex**，写进 `~/.codex/config.toml`：

```toml
[mcp_servers.rimarcho]
command = 'C:\Tools\RimArcho\archo.exe'
args = ["mcp", "--tools", "grouped"]
```

然后就可以问，比如：“我的日志里有 `Patch operation … failed` 报错，是哪个 Mod 的问题？”或者直接贴一段调用栈。工具调用可以传 `env` 使用另一个游戏配置，传 `game_version` 按另一个游戏版本分析。`guide` 工具给出每个工具的完整说明，agent 不需要额外的技能。

## 排错实测

**Archo MCP 排错实测。** 在 Pi Agent 中用 DeepSeek V4.1 Flash 做 A/B 测试。测试环境是真实的 RimWorld 1.6 和 35 个真实 Mod，注入 5 类常见故障。agent 要找出出问题的 Mod 并交上修复；修复后重启游戏，新增的报错全部消失才算通过。每道题每组跑 3 次，每次限时 15 分钟。

| 故障 | 带 Archo MCP | 不带 |
| --- | --- | --- |
| XML 类名写错 | 3/3 · 1.3M token | 3/3 · 3.0M |
| 补丁与加载顺序冲突 | 3/3 · 2.9M | 2/3 · 1.6M |
| Harmony 补丁的目标方法不存在（需要重新编译 DLL） | 3/3 · 2.3M | 2/3 · 3.3M |
| 缺少前置 Mod | 3/3 · 2.4M | 1/3 · 4.4M |
| 报错指向无辜的 Mod | 3/3 · 2.3M | 2/3 · 2.6M |
| **合计** | **15/15** · 平均 2.3M | 10/15 · 平均 3.0M |

Archo MCP 让 agent 更会找错、修错，token 也用得更少：平均每个排错任务约 ¥0.017。

<p align="center"><img src="../docs/assets/readme/zh/14-mcp-ab.webp" width="720" alt="Archo MCP 排错实测结果"></p>
