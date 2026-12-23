[English](privacy.md) | 简体中文

# 隐私与安全

RimArcho 的设计原则是尊重你的文件。它会写入的全部内容，以及卸载如何逐项撤销，见 [02 · 文件写入与卸载](../docs/specs/02-file-writes-and-uninstall.md)（英文）。

**它会动什么**

- **`ModsConfig.xml`**，只在你保存或启动列表时写入。旧文件作为备份留在旁边，新文件原子替换。
- **游戏 `Mods/` 文件夹里的链接**，名字以 `_Archo_` 开头，指向 SteamCMD、额外目录里的 Mod 和随附的 Archo Monitor。它只创建和删除带这个前缀的链接，从不写入链接目标。
- **你要求的操作：** Mod 的备份版本、PNG 旁边的 DDS 贴图、Mod 配置的值（先把文件复制为 `.rimarcho.bak`）、存档的重命名和复制、RSC 修复（验证完整性会覆盖有差异的文件）。
- **它自己的数据：** `%APPDATA%\RimArcho\`（数据库、列表历史、缓存）和托管目录 `%LOCALAPPDATA%\RimArcho\`（SteamCMD、工具、下载的 Mod），Linux 上是 XDG 目录。

**它从不做什么**

- 没有崩溃上报；统计只有一项[每日使用计数](#每日使用计数)，发送前由你选择开或关。所有联网行为以及关闭方法见下文。
- Steam 密码和 Steam 令牌验证码只会输入到你电脑上的 SteamCMD 窗口里。SteamCMD 要求输入时，你可以交给 RimArcho 代为输入到那个窗口（也可以自己在窗口里输入）。它们从不保存、不写入日志、不经网络发送，也不会出现在反馈报告里。LoversLab 只在网站自己的页面里登录。
- 从不永久删除你的内容：移除的 Mod、存档、整合包和设置文件都进回收站，列表的每次改动都能撤销。
- AI agent 的改动和你的一样，只有在列表保存或启动时才会写入游戏；agent 也被要求在任何写入前先征得你的同意。
- 反馈报告只在你点击发送时才会发出，发送前你能看到全部内容。

## 哪些内容会联网

RimArcho 只向作者发送三样东西：你亲自发送的反馈报告、你同意发送的慢检查耗时，以及你没关掉的[每日使用计数](#每日使用计数)。它的全部联网行为都列在这里。大多数请求带有请求头 `RimArcho (+https://github.com/ToumanLin/RimArcho)`，和任何连接一样也会带上你的 IP 地址。开关在设置里，或用 `archo config set <键> <值>` 设置。

**自动进行的**，只在窗口或 `archo tui` 打开时（命令行和 `archo mcp` 从不）：自动检查在启动 20 秒后开始，除注明外每项每天最多一次。`updates.auto off`（设置 › 关于，“自动检查更新”）会全部停止。它们不能逐项关闭；`updates.interval` 只改变频率。

| 内容 | 发往 | 发送什么 | 另可关闭的方式 |
| --- | --- | --- | --- |
| RimArcho 更新检查 | `api.github.com`；Windows 上还有 `api.steampowered.com`（Archo Monitor 物品的介绍）和蓝奏云分享（`rimarcho.lanzn.com`、`apifile.woozooo.com`、`developer4.lanrar.com`） | 不含你的信息 | `updates.source github` 只用 GitHub |
| 已知恶意 Mod 名单（随更新检查，每天至多一次） | `github.com`（发布 `known-bad`）；不通时用创意工坊 Archo Monitor 带来的名单（若已安装） | 不含你的信息 | — |
| Mod 更新检查 | `api.steampowered.com`；你从 Git、下载页、LoversLab 订阅的 Mod 所在的网站 | 用 SteamCMD 下载的 Mod 的工坊 ID；对 LoversLab，若你连接了账号，会带上你的 LoversLab 会话 | — |
| LoversLab 会话续期（每 4 小时） | `www.loverslab.com` | 你的 LoversLab 会话，仅在你连接了账号时 | 断开账号 |
| 工具版本（每周；只查 RimArcho 安装的工具） | Valve 的 SteamCMD 更新服务器、`api.github.com`（todds） | 不含你的信息 | — |
| 社区数据：排序规则、Steam 数据库、替代 Mod | `raw.githubusercontent.com` | 不含你的信息 | 把 `data.rules.url`、`data.steamdb.url`、`data.replacements.url` 设为本地文件 |
| Archo Monitor 更新 | `api.steampowered.com`，然后 SteamCMD 匿名登录 | 不含你的信息 | — |
| [每日使用计数](#每日使用计数)（每个 UTC 日一次） | 反馈中转站 `rimarcho-feedback.toumanlin.workers.dev` | 这台电脑上生成的随机编号、RimArcho 版本、窗口还是 TUI、Windows 版本、Linux 或 macOS、界面和系统语言、游戏配置的游戏版本 | `usage.ping off`（设置 › 关于） |
| [共享公开 Mod 信息](#每日使用计数)，仅在你打开时（每个 UTC 日一次，最多 5 条） | 反馈中转站 | 用同一个随机编号：社区数据库缺少时，创意工坊物品的编号和它声明的 packageId；翻译包的创意工坊编号、它翻译的 Mod 的编号和语言 | `facts.share off`（默认关闭，只有你打开才发送） |
| 你发送过的反馈的回复（窗口启动时和打开反馈页时） | 反馈中转站 `rimarcho-feedback.toumanlin.workers.dev` | 报告编号和它的回复令牌 | `feedback.replies off` |

**你查看或操作时才会进行的：**

| 内容 | 发往 | 发送什么 | 关闭方式 |
| --- | --- | --- | --- |
| 举报可疑 Mod，只在你按“发送”时 | 反馈中转 `rimarcho-feedback.toumanlin.workers.dev` | 这个 Mod 的工坊 ID、RimArcho 版本、安全扫描的结果、它的 DLL 的 SHA-256 和你的备注，发送前全部给你看；绝不发送文件、路径、Mod 列表或账号 | 你不发送就不会发 |
| 选中 Mod 时读取它的工坊介绍 | `api.steampowered.com` | 它的工坊 ID | `workshop.fetch off` |
| 介绍里的图片 | Mod 作者使用的图床 | 普通的图片请求 | `workshop.images off`（或 `workshop.fetch off`） |
| 合集：导入合集，以及打开“全部列表”时重新读取列表关注的合集 | `api.steampowered.com` | 合集 ID | 没有开关（取消关注该合集） |
| RSC 下载、校验和版本历史 | GitHub（首次获取组件）、Steam 及其内容服务器 | 工坊 ID、版本清单和文件块请求 | 选择 SteamCMD 引擎停用 RSC |
| RSC 账号下载、合集修改 | Steam | 登录凭据、条目 ID 和请求的合集操作 | 逐次确认；可选用 Windows 当前用户加密保存登录，`archo workshop forget-login` 删除本机记录 |
| 订阅、下载 Mod 或游戏 | SteamCMD 和 Steam 客户端（它们自己连接 Valve）；`api.steampowered.com` | 工坊 ID；使用账号时的 Steam 账号名（密码只输入到你电脑上的 SteamCMD 窗口，RimArcho 不发送它） | 每次都由你发起 |
| 安装 SteamCMD、todds 或 RimArcho 更新 | Valve 的 SteamCMD 下载、GitHub（更新还有蓝奏云） | 不含你的信息 | 每次都由你发起 |
| Can it run 检查超过 30 秒时的耗时：你点“发送”时，或针对当前版本会发送的数据种类选过“总是发送”时，不再询问，每天最多一次（新版本增加数据种类时会重新询问） | 反馈中转站，作为一条评论加到一个**公开的** GitHub issue | RimArcho 版本、系统、游戏版本、启用和已安装的 Mod 数、每一步的耗时（包括启动检查进程和窗口之后的处理）、读取了多少个 Def 文件和多少字节以及各用多久（最慢的一个文件只发耗时和大小，不发文件名）、检查用的 CPU 时间、检查期间电脑睡眠了多久和 RimWorld 是否在运行、是首次检查还是重复检查、最慢的 10 个补丁操作和 5 个 DLL 及其 Mod 的 packageId 和创意工坊 ID、操作的类名、XPath 和 Mod 文件夹内的补丁文件、CPU 型号和线程数、内存、SSD 还是 HDD；不含本机路径、用户名或账号（询问时可以查看要发送的原文） | `feedback.timings off` |
| 反馈报告 | 反馈中转站，它会建成一个**公开的** GitHub issue | 你写的内容、你留的联系方式（不放进 issue），以及你勾选的信息：版本、系统、启用的 Mod、日志错误、隐去用户名的路径 | 你看过内容并点发送 |
| 写功能建议时列出已有建议 | 反馈中转站 | 不含你的信息 | 没有开关 |
| 导入 Rentry 列表 | `rentry.co` | 页面 ID | 由你发起 |

### 每日使用计数

为了知道有多少人在用 RimArcho、用哪些版本和语言、有没有继续用，窗口或 `archo tui` 开着时，RimArcho 每天发送一条很小的记录。发送前你会在首次使用引导（或一次性的提示卡片）里选择开或关；命令行和 `archo mcp` 从不发送，AI 代理也不能把它打开。

- **编号**：第一次时在你电脑上随机生成。它不是你的 Steam 账号，也不是你电脑或你本人的名字，RimArcho 别处也不用它。它只用来让一份安装每天算一次，并在下次被认出来。
- **发送的内容**：这个编号、RimArcho 版本和是否预发布版、窗口还是 TUI、Windows 10、11、Linux 或 macOS、界面语言和系统语言、各游戏配置的游戏版本。不含 Mod、列表、路径、存档、账号或硬件信息。设置 › 关于 › “发送的内容”可以看到下一条记录的原文。
- **中转站保存什么**：每个编号每天一行，保留 180 天；之后只留不带编号的总数。和任何连接一样，它能看到你的 IP 地址，只用来限制同一地址每天最多 50 条；地址和它的哈希都不保存。
- **你能做的**（设置 › 关于，或 `archo usage`）：关掉（`usage.ping off`）、查看中转站在你编号下存了什么（`archo usage held`）、一次删掉全部（`archo usage forget`）、换一个新编号（`archo usage reset-id`）。关掉自动检查（`updates.auto off`）时也不会发送。
- **共享公开 Mod 信息**是另一个单独的选择，默认关闭，只有你打开才会发送（设置 › 关于 › “分享公开的 Mod 信息”）。它帮其他玩家补全社区数据库：创意工坊物品声明的 packageId，以及翻译包翻译的是哪个 Mod。只含创意工坊编号、packageId 和语言，每天最多 5 条，用同一个编号发送，所以中转站能知道你这份 RimArcho 有其中哪些物品。保存 180 天，`archo usage forget` 会和其他记录一起删除。每一条进入 RimArcho 的数据之前，我都会先对照创意工坊核实。

**怎样连接。** 默认走 Windows 代理（`network.proxy`：`system`、`off` 或代理地址）。GitHub 请求失败时会改走公共 GitHub 镜像（`gh-proxy.com`、`gh.monlor.com`、`ghm.078465.xyz`），镜像能看到所请求的 GitHub 地址；RimArcho 自身的更新信息和校验文件从不经过镜像。`network.github_mirror off` 可关闭。请求失败且没有设置代理时，RimArcho 会试探你本机（127.0.0.1）上常见的代理端口。蓝奏云直接连接、不走代理；RimArcho 会回答它简单的防机器人校验（固定计算，不运行网页脚本），并且和读取你订阅的下载页时一样，发送浏览器的 User-Agent。从 Git 订阅的 Mod 检查更新时不使用代理设置。你打开的链接交给你的浏览器。

游戏内 Mod [Archo Monitor](../README.zh-CN.md#archo-monitor) 没有任何联网代码：它只把日志写在你的存档旁边。RimArcho 不修改 Windows 设置，只读取注册表（代理设置、Steam 所在目录）。

**卸载**（设置里，或 `archo uninstall`）会先列出要移除的内容，再移除它的链接和数据，你的游戏、Mod 和存档保持原样。
