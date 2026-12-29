# 用 RimArcho 开发 Mod

这份指南写给 Mod 作者，讲 RimArcho 1.2.0 里能帮你写 Mod、查问题、测试和发布的功能。玩家日常用法见[用户指南](user-guide.zh-CN.md)。

这些功能大多在命令行（`archo`）和 AI agent（MCP）里；窗口里能用的地方会单独注明。下面的命令都在终端里运行；`<ref>` 可以是 Mod 名称、包名、工坊 ID 或文件夹名。

## 目录

1. [准备一个开发用的游戏配置](#1-准备一个开发用的游戏配置)
2. [Mod 放在哪里](#2-mod-放在哪里)
3. [改完以后：检查 Def、补丁和 Harmony](#3-改完以后检查-def补丁和-harmony)
4. [读游戏和别人 Mod 的代码](#4-读游戏和别人-mod-的代码)
5. [编译](#5-编译)
6. [在游戏里验证](#6-在游戏里验证)
7. [读报错](#7-读报错)
8. [让 AI agent 帮忙](#8-让-ai-agent-帮忙)
9. [发布到创意工坊](#9-发布到创意工坊)
10. [速查表](#10-速查表)
11. [目前还没有的](#11-目前还没有的)

---

## 1. 准备一个开发用的游戏配置

开发时最好别用你平时玩的存档和设置。给同一份游戏再登记一个游戏配置，让它使用**独立存档**：

```powershell
archo env add dev --game "D:\SteamLibrary\steamapps\common\RimWorld" --saves own --launch direct
archo env use dev
```

- `--saves own` 让这个配置有自己的数据文件夹（游戏的 `-savedatafolder`），存档、`Prefs.xml`、Mod 设置和 `ModsConfig.xml` 都和平时玩的分开。在这个配置里打开开发者模式，不会影响你平时的游戏。
- `--launch direct` 直接启动游戏程序，不经过 Steam。
- 要给游戏加参数，用 `archo env set dev --launch-args "-quicktest"`（传空字符串 `""` 去掉参数）。
- 窗口里也可以操作：**游戏** 页面（`shift+8`）的 **存档** 选 **独立存档**，**附加参数** 填参数。

同时开发 1.6 和 1.7 时，两份安装各登记一个配置即可。列表在配置之间共用，每个配置记住自己用哪个列表；用 `archo plan versions <列表> 1.6` 标明一个列表适用的版本。

另外准备两样工具（RimArcho 不会替你安装）：

- **.NET SDK**：编译 C# 需要。
- **ilspycmd**：反编译需要。装好 .NET SDK 后运行 `dotnet tool install --global ilspycmd`，然后重开终端。

## 2. Mod 放在哪里

**自己的 Mod**：放在游戏的 `Mods/` 文件夹，或者放在别处，再把那个文件夹加为额外文件夹：

```powershell
archo folder add extra "D:\ModDev"
```

额外文件夹里的 Mod 被列表启用后，RimArcho 保存列表时会在游戏的 `Mods/` 里放一个 `_Archo_…` 链接，指向你的开发文件夹。链接不是复制，你改的就是游戏读到的那一份。

**不要在创意工坊文件夹里改 Mod**：Steam 一更新就会覆盖。要改别人的 Mod（修 bug、做兼容），先把它锁定成本地副本：

```powershell
archo pin <ref>
```

`pin` 默认把 Mod 复制进备份库，能切换时让当前列表改用副本。加 `--into-mods` 可直接复制到游戏的 `Mods/`，加 `--no-swap` 可保留列表原来的选择。`archo unpin <ref>` 换回原版（副本保留）。窗口里是 Mod 库的 **备份这个版本**。

**改完以后重新扫描**：窗口按 `R`，或运行 `archo scan`。扫描是增量的，只读有变化的文件。`archo changes <ref>` 列出这个 Mod 自上次游玩以来变了什么。

## 3. 改完以后：检查 Def、补丁和 Harmony

RimArcho 会分析列表里每个 Mod 的 Def、XML 补丁和 Harmony 补丁，不用启动游戏就能看出很多问题。

**问题总览**

```powershell
archo problems                 # 声明、Def、补丁、Harmony 和最新日志里的问题
archo problems show <p:ref>    # 一个问题的证据
```

窗口里是 **诊断 › 检查** 页面。

**Def**

```powershell
archo def ThingDef/Gun_Revolver   # 谁定义了它，谁补丁了它
archo def --mod <ref> --all         # 一个 Mod 定义的全部 Def
```

**XML 补丁**

```powershell
archo patches --mod <ref>                  # 这个 Mod 的补丁操作和模拟结果
archo patches --mod <ref> --failed         # 只看没匹配到任何东西的操作，附原因
archo patches --target ThingDef/Gun_Revolver
```

补丁结果是按当前列表的加载顺序模拟出来的，`--failed` 能直接找出 XPath 写错或目标 Mod 没加载的补丁。

**Harmony 补丁**

```powershell
archo harmony --mod <ref>                          # 这个 Mod 打了哪些 Harmony 补丁
archo harmony --target Pawn_HealthTracker.MakeDowned  # 谁补丁了这个方法
archo harmony --shared                             # 被多个 Mod 同时补丁的方法
```

**两个 Mod 之间的关系**

```powershell
archo why <A> <B>   # 顺序、依赖、冲突、覆盖、共同补丁的方法
```

**移植到另一个游戏版本**：`def`、`patches`、`harmony` 都可以加 `--game-version 1.7`，按另一个版本的文件夹分析（按那个版本会加载的文件夹），不用切换游戏配置。

窗口里，选中 Mod 按 `enter` 打开详情，**技术信息** 区域（`6`）列出它的 Def、补丁、Harmony 补丁和规则。

## 4. 读游戏和别人 Mod 的代码

RimArcho 用 ilspycmd 把程序集反编译进**源码库**（默认在 RimArcho 本地文件夹的 `source` 下），反编译一次后可以反复搜索。

**看一个 Mod 的代码**

```powershell
archo source <ref>                                   # 反编译这个 Mod 的程序集
archo source <ref> --type MyMod.CompShield           # 看一个类型（太长时只给开头和成员索引）
archo source <ref> --type MyMod.CompShield --member CompTick
```

**搜索代码**

```powershell
archo source search "MakeDowned" --in <ref>     # 只搜这些 Mod
archo source search "MakeDowned" --game         # 只搜游戏本体
archo source search "MakeDowned" --in <ref> --game # 同时搜指定 Mod 和游戏本体
archo source search "MakeDowned" --implicated   # 只搜最新日志和 Harmony 警告指向的 Mod
archo source search "Make\w+Downed" --regex --in <ref>
archo source search "MakeDowned" --active       # 需要反编译时先看预估
archo source search "MakeDowned" --active --yes # 搜所有启用的 Mod
```

没反编译过的程序集会在搜索前先反编译；用 `--budget <秒>` 限制花在反编译上的时间。

**比较两次编译结果**

```powershell
archo source diff old\MyMod.dll new\MyMod.dll
```

列出改动的方法、成员和程序集引用、特性。用来确认一次编译到底改了什么，或者看别人 Mod 的两个版本之间差在哪。

**窗口里**：**Mod 库 › 搜索文件** 默认搜索 Def、补丁和 `About.xml`，也可以勾上 C# 代码一起搜（按需反编译）。**设置 › 文件夹与储存 › 文件夹** 里可以移动或清理源码库，也可以提前反编译。

## 5. 编译

Mod 自带 `.csproj` 时，`archo mod <ref>` 的详情里会有一个 `build:` 区块：源码文件夹、目标框架、用到的包、DLL 输出位置、要运行的命令，以及电脑上有没有 .NET SDK。这些都是从文件里读出来的，RimArcho 什么也没运行。

在 `build:` 指出的文件夹里：

```powershell
dotnet restore
dotnet build -c Release
```

几个常见的坑：

- **找不到 `Assembly-CSharp.dll`**：项目用相对的 HintPath 找游戏程序集，Mod 换了位置（比如被 `pin` 到备份库）就找不到了。把 HintPath 指向游戏的 `Managed` 文件夹（1.6：`RimWorldWin64_Data/Managed`；1.7：游戏根目录），或者改用 `Krafs.Rimworld.Ref` 包。
- **用了 publicizer**（`Krafs.Publicizer`，或标了 `Publicize` 的引用）：只能用 `dotnet build` 编译。自己用 csc 或 mcs 编出来的 DLL 能加载，但第一次访问私有成员就会抛 `FieldAccessException` 或 `MethodAccessException`。`archo mod <ref>` 发现输出的 DLL 是这种编译结果时，会标 `built: !!`。
- **.NET Framework 项目**（net472、net48）报找不到 reference assemblies：装 `Microsoft.NETFramework.ReferenceAssemblies` 包或 .NET Framework 开发者包。

**改别人的 Mod，优先写一个小补丁 Mod**，而不是改它的源码重编：一个新 Mod，`About.xml` 里 `loadAfter` 原 Mod，`Assemblies/` 里放一个只引用 Lib.Harmony 和游戏的小 DLL。原 Mod 更新后补丁照样有效，也不用碰原 Mod 的文件。只发 DLL、不带源码的 Mod，反编译出来的代码通常不能直接编译，更应该这样做。

编译通过只说明代码能编译，还要在游戏里跑一遍（下一节）。

## 6. 在游戏里验证

### 试运行

```powershell
archo test run                    # 用当前列表启动游戏，到主菜单为止，收集启动报错后关掉游戏
archo test run --map --ticks 4000 # 进一张快速测试地图，跑 4000 个 tick（正常速度约 67 秒）
archo test run --save MySave      # 读一个存档再跑
archo test run dev-list --env dev # 指定列表和游戏配置
```

试运行用的是独立的数据文件夹：不动你的存档、设置和 `ModsConfig.xml`，需要的链接只在这次运行时放进 `Mods/`。结果里有这次运行的报错，并按 Mod 归类。

- 1.7 默认不连接 Steam。游戏和 Mod 仍可访问网络。加 `--online` 允许游戏连接 Steam。
- 在 Windows 上，1.7 默认隐藏窗口，加 `--visible` 可显示窗口。Linux 上的试运行和 1.6 的试运行一直显示窗口。
- `--timeout` 限制最长时间（默认 10 分钟）。
- `--json` 输出 JSON，方便脚本处理。

试运行会和上次游玩的日志、上一次可比的试运行对比，告诉你这次改动修好了什么、又弄坏了什么。窗口里还没有试运行按钮。

### 常驻会话（1.7）

长列表冷启动要好几分钟。1.7 可以让游戏一直开着停在主菜单，后面的试运行直接复用：

```powershell
archo test session start          # 启动并停在主菜单（不连接 Steam）
archo test run --map --resident   # 复用这个游戏跑测试地图（几秒，冷启动要几十秒）
archo test query errors           # 只读查询：state、mods、defs、errors
archo test session stop
```

列表、顺序或任何 Mod 的文件一变，常驻运行就会拒绝，要重新 `session start`。改完代码重编后也一样。会话 30 分钟没用会自己结束（`--idle` 可改）。

### 探针 Mod：验证游戏里的实际行为

要确认“某个 Mod 在游戏里到底会不会这样”，静态分析和读代码都不够时，可以写一个**探针**：一个很小的测试 Mod，在快速测试地图上布置场景、跑一段时间、把结果写进日志。

RimArcho 自带一个 `rimworld-probe` skill（在程序包的 `skills/rimworld-probe` 里），带好了项目骨架和脚本，只需要写一个 `Scenario.cs`。它主要是给 AI agent 用的，自己用也可以，用法见里面的 `SKILL.md`。写好的探针可以这样跑：

```powershell
archo test run --probe D:\work\probe --json
archo test run --probe D:\work\probe --probe-after <包名>   # 放在某个 Mod 后面加载
```

### 性能（1.7）

```powershell
archo lag MySave          # 用 Archo Monitor 的分析器跑这个存档，列出最耗时的 Mod
archo lag MySave --deep   # 还给每个 Mod 的 Harmony 补丁和自己的方法计时（多花几分钟）
```

## 7. 读报错

- **窗口**：**游戏日志** 页面按 Mod 归类报错，并说明为什么归到这个 Mod（用户指南第 9 节）。
- **命令行**：`archo log` 把最新 `Player.log` 的报错归到 Mod，给出分组、每个 Mod 的角色、证据和下一步。`archo pattern` 列出常见报错类型的成因和修法。
- **Archo Monitor**：RimArcho 自带的游戏内伴侣 Mod，能在游戏里记录更多信息（例如 Mod 设置界面）。默认会加进列表。

试运行的报错只算这次运行的，不会混进你平时玩的游戏日志。

## 8. 让 AI agent 帮忙

上面这些功能都能通过 MCP 交给 AI agent（Claude Code、Codex、Cursor 等）。运行下面的命令，按它打印的配置把 `archo` 接进你的 AI 客户端：

```powershell
archo mcp config
```

接好以后，agent 可以自己查 Def 和补丁、读反编译的代码、跑试运行和探针、读日志。`archo guide` 是 agent 读的工作流说明，你也可以看：

```powershell
archo guide diagnose   # 查一个报错或崩溃的流程
archo guide rebuild    # 用 Mod 自带的源码重新编译
archo guide plans      # 列表、Mod 库，以及安全地改 Mod 文件
```

按这份配置，agent 能用到全部工具，包括发布 Mod。发布一定先预览，由你确认后 agent 才能真正发布。

## 9. 发布到创意工坊

RimArcho 可以不开游戏，直接通过已登录的 Steam 客户端发布或更新你自己的 Mod。每次都先预览，确认后再发：

```powershell
# 第一次发布
archo workshop publish D:\ModDev\MyMod --new-item
archo workshop publish D:\ModDev\MyMod --new-item --yes --token <预览给出的 token>

# 更新
archo workshop publish D:\ModDev\MyMod --note "修复了……"
archo workshop publish D:\ModDev\MyMod --note "修复了……" --yes --token <token>
```

- 预览列出目标物品、Steam 上每个字段会被替换还是保留、要上传的文件和大小、跳过的文件和警告。`--show files` 等参数可以看某一部分的全文。没有联系 Steam，也没有写任何文件。
- token 是文件内容、目标物品和所有字段的哈希。预览之后文件或字段有任何变化，带 token 的发布会在联系 Steam 前被拒绝，要重新预览。
- 第一次发布默认为私有（`--visibility` 可改），物品 ID 写进 `About/PublishedFileId.txt`。更新时说明和可见性默认保持不变；标题、标签（Mod 和支持的版本）、全部文件和预览图会被替换。
- 版本控制文件、编辑器文件、`Source` 里或项目旁边的 `bin`、`obj` 编译产物不会上传；`--exclude` 可以再排除别的。Mod 里有链接时拒绝发布。
- `--description`、`--description-zh` 和 `--description-ko` 用 BBCode 文件设置说明（后两个同时设置简体中文、韩语的标题和说明）；`--preview` 换预览图。
- 需要 64 位的 Windows、Linux 或 macOS，Steam 客户端开着并登录了拥有游戏和这个物品的账号。RimArcho 不会问你要密码。第一次发布时 Steam 可能要求你在物品页面接受创意工坊协议，接受之前别人看不到这个物品。

## 10. 速查表

| 想做什么 | 命令 |
| --- | --- |
| 开发用的独立配置 | `archo env add dev --game <dir> --saves own` |
| 加入开发文件夹 | `archo folder add extra <dir>` |
| 改别人的 Mod 前先锁定 | `archo pin <ref>` |
| 改完重新扫描 | `archo scan`（窗口 `R`） |
| 所有问题 | `archo problems` |
| 没生效的 XML 补丁 | `archo patches --mod <ref> --failed` |
| 谁补丁了这个方法 | `archo harmony --target <Type.Method>` |
| 按另一个版本分析 | 加 `--game-version 1.7` |
| 反编译、看类型 | `archo source <ref> --type <Namespace.Type>` |
| 搜代码 | `archo source search <词> --in <ref>`（`--game` 含游戏本体） |
| 比较两个 DLL | `archo source diff <old> <new>` |
| 编译信息 | `archo mod <ref>`（`build:` 区块） |
| 试运行 | `archo test run [--map] [--save <存档>]` |
| 1.7 常驻会话 | `archo test session start` / `archo test run --resident` |
| 探针 | `archo test run --probe <folder>` |
| 归类报错 | `archo log` |
| 接入 AI | `archo mcp config` |
| 发布 | `archo workshop publish <folder>`，再加 `--yes --token` |

## 11. 目前还没有的

- 窗口里还没有开发相关的页面：反编译管理、编译、试运行结果和发布目前只在命令行和 MCP 里（窗口里只有搜索文件里的 C# 搜索，以及设置里源码库的移动和清理）。
- RimArcho 不会替你安装 .NET SDK 和 ilspycmd，也不会替你运行 `dotnet build`。
- 常驻会话、不连接 Steam 的试运行和 `lag` 只支持 1.7。
