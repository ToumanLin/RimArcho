[English](privacy.md) | 简体中文

# 隐私与安全

RimArcho 的设计原则是尊重你的文件。它会写入的全部内容，以及卸载如何逐项撤销，见 [02 · 文件写入与卸载](../docs/specs/02-file-writes-and-uninstall.md)（英文）。

**它会动什么**

- **`ModsConfig.xml`**，只在你保存或启动列表，或卸载 RimArcho 时写入（卸载会移除它自己的条目，或恢复备份）。旧文件作为备份留在旁边，新文件原子替换。
- **游戏 `Mods/` 文件夹里的链接**，名字以 `_Archo_` 开头（整合包是 `!ArchoPack_`），指向 SteamCMD、额外目录里的 Mod 和随附的 Archo Monitor。它只创建和删除带这些前缀的链接，从不写入链接目标。
- **按你的要求启动游戏所需的小文件：** 直接启动游戏时，游戏目录里缺少的 `steam_appid.txt`；缺少的 Mod 配置文件，从同一个 Mod 在另一个文件夹名下的配置复制而来。
- **你要求的操作：** Mod 的备份版本、PNG 旁边的 DDS 贴图、Mod 配置的值（先把文件复制为 `.rimarcho.bak`）、存档的重命名和复制、把 Mod 副本换成另一个版本、写进你所发布 Mod 的工坊 ID（`About/PublishedFileId.txt`）、RSC 修复（**验证完整性**会覆盖有差异的文件，并且不备份它们）。**转为 Steam 订阅**和重建 Steam 的工坊安装列表，也会在你确认后写入 Steam 的创意工坊文件夹。
- **它自己的数据：** `%APPDATA%\RimArcho\`（数据库、列表历史、缓存）和托管目录 `%LOCALAPPDATA%\RimArcho\`（SteamCMD、工具），Linux 上是 XDG 目录。它下载和复制的 Mod 放在游戏所在磁盘根目录的 `RimArcho\` 文件夹，或放在托管目录。

**它从不做什么**

- 没有崩溃上报。统计只有你同意过的这些：[每日使用计数和回退诊断](#每日使用计数)，以及[改善网络连接](#改善网络连接)。所有联网行为以及关闭方法见下文。
- Steam 密码和 Steam 令牌验证码只会输入到你电脑上的 SteamCMD 窗口里。SteamCMD 要求输入时，你可以交给 RimArcho 代为输入到那个窗口（也可以自己在窗口里输入）。它们从不保存、不写入日志、RimArcho 不会经网络发送，也不会出现在反馈报告里。RSC 从不询问密码：你用 Steam 令牌二维码批准它登录。LoversLab 只在网站自己的页面里登录。
- 从不永久删除你的 Mod、存档、整合包和设置文件：移除的都进回收站，列表能撤销最近 100 步。被“验证完整性”覆盖的文件找不回来，它开始前会说明。RimArcho 会直接删除的只有它自己生成的文件：超过五份的旧自动存档备份（你手动做的备份会保留），以及它转换的 DDS 贴图。
- AI agent 对列表的改动和你的一样，保存或启动时才写入游戏；它改 Mod 设置则立即写入。agent 被要求在任何写入前先征得你的同意，但会不会照做取决于你用的 agent 和它的设置。
- 反馈报告只在你点击发送时才会发出，发送前你能看到全部内容。

## 哪些内容会联网

RimArcho 只向我发送两类东西：你亲自发送的（反馈报告、可疑 Mod 举报、给建议的 +1、慢检查的耗时），以及你同意过的（[每日使用计数](#每日使用计数)和随它的回退诊断、分享公开的 Mod 信息、[改善网络连接](#改善网络连接)）。它的全部联网行为都列在这里。大多数请求带有请求头 `RimArcho (+https://github.com/ToumanLin/RimArcho)`，和任何连接一样也会带上你的 IP 地址。开关在设置里，或用 `archo config set <键> <值>` 设置。

下文的“反馈中转站”是我的服务器 `feedback.zixianz.com`，运行在 Cloudflare 上。

**自动进行的**，只在窗口或 `archo tui` 打开时（命令行和 `archo mcp` 从不）：自动检查在启动 20 秒后开始，除注明外每项每天一次。这是默认频率，`updates.interval` 可以把间隔减半或加倍。`updates.auto off`（设置 › 关于，“自动检查更新”）会全部停止，更新说明和反馈回复除外，它们有自己的开关。

| 内容 | 发往 | 发送什么 | 另可关闭的方式 |
| --- | --- | --- | --- |
| RimArcho 更新检查 | `api.github.com`；Windows 上还有 `api.steampowered.com`（Archo Monitor 物品的介绍）和蓝奏云分享（`rimarcho.lanzn.com`、`apifile.woozooo.com`、`developer4.lanrar.com`） | 不含你的信息 | `updates.source github` 只用 GitHub |
| 已知恶意 Mod 名单（随更新检查，每天至多一次） | `github.com`（发布 `known-bad`）；不通时用创意工坊 Archo Monitor 带来的名单（若已安装） | 不含你的信息 | — |
| Mod 更新检查 | `api.steampowered.com`，装好 RSC 后也会经 RSC 问 Steam；你从 Git、下载页、LoversLab 订阅的 Mod 所在的网站 | RimArcho 用 SteamCMD 或 RSC 下载的 Mod 的工坊 ID；对 LoversLab，若你连接了账号，会带上你的 LoversLab 会话 | — |
| 最新几个更新的更新说明（在上面的检查之后，以及扫描之后） | `steamcommunity.com`；Git Mod 是 `api.github.com` 或 `gitlab.com` | 工坊 ID 或仓库名 | `workshop.fetch off`（`updates.auto off` 只停止检查之后的那次） |
| LoversLab 会话续期（每 4 小时，快到期时会提前） | `www.loverslab.com` | 你的 LoversLab 会话，仅在你连接了账号时 | 断开账号 |
| 工具版本（每周；只查 RimArcho 安装的工具） | Valve 的 SteamCMD 更新服务器、`api.github.com`（todds） | 不含你的信息 | — |
| 社区数据：排序规则、Steam 数据库、替代 Mod、已知可在更新的游戏版本上使用的 Mod、翻译对照表；你打开了推荐名称时还有推荐名称 | `raw.githubusercontent.com`、`github.com` | 不含你的信息（推荐名称会请求你所用语言的文件） | 把 `data.rules.url`、`data.steamdb.url`、`data.replacements.url`、`data.noversionwarning.url` 设为本地文件；`modtext.show off`（默认关闭，只有你打开才下载） |
| Archo Monitor 更新 | `api.steampowered.com`，然后 SteamCMD 匿名登录 | 不含你的信息 | — |
| [每日使用计数](#每日使用计数)，仅在你打开时（每个 UTC 日一次） | 反馈中转站 | 这台电脑上生成的随机编号、RimArcho 版本、窗口还是 TUI、Windows 版本、Linux 或 macOS、界面和系统语言、游戏配置的游戏版本 | `network.fallback off` |
| [分享公开的 Mod 信息](#每日使用计数)，仅在你打开时（每个 UTC 日一次，最多 5 条） | 反馈中转站 | 用同一个随机编号：社区数据库缺少时，创意工坊物品的编号和它声明的 packageId；翻译包的创意工坊编号、它翻译的 Mod 的编号和语言 | `facts.share off`（默认关闭，只有你打开才发送） |
| [改善网络连接](#改善网络连接)的连接测试，仅在你打开时（7 天内最多一次） | 反馈中转站、我在北京的服务器、`raw.githubusercontent.com`、`gitgud.io` | 见下文 | `network.research off`（默认关闭，只有你打开才进行） |
| 你发送过的反馈和可疑 Mod 举报的回复（窗口启动时、每 3 小时和打开反馈页时） | 反馈中转站 | 报告编号和它的回复令牌 | `feedback.replies off` |

**你查看或操作时才会进行的**，无论是在窗口、TUI、命令行，还是通过 AI agent：

| 内容 | 发往 | 发送什么 | 关闭方式 |
| --- | --- | --- | --- |
| 举报可疑 Mod，只在你按“发送”时 | 反馈中转站 | 这个 Mod 的工坊 ID、RimArcho 版本、安全扫描的结果、它的 DLL 的 SHA-256 和你的备注，发送前全部给你看（命令行用 `archo security report` 查看，加 `--send` 会直接发送）；包括本地记录的工坊更新时间、触发警告的文件相对路径、类型、大小、规则和哈希，不含绝对路径、Mod 列表或账号。仅在你选择时，才会附上这些文件（合计最多 20 MiB）。文件内容可能包含个人信息，会在本机加密给维护者，直接发往中转站，不经过北京。附件在中转站保留最多 30 天；上传中断后可在本次会话内用内存中的密文重试，限 30 分钟 | 你不发送就不会发 |
| 选中 Mod 时读取它的工坊介绍 | `api.steampowered.com`；你的语言的页面来自 `steamcommunity.com` | 它的工坊 ID 和界面语言 | `workshop.fetch off` |
| Mod 的更新说明 | `steamcommunity.com`；Git Mod 是 `api.github.com` 或 `gitlab.com` | 它的工坊 ID 或仓库名 | `workshop.fetch off` |
| 选中没有你的语言的 Mod 时，查找翻译包 | `api.steampowered.com`；翻译对照表里没有时，还有 `steamcommunity.com`（创意工坊搜索） | 翻译包的工坊 ID；搜索时是这个 Mod 的名字和表示你的语言的词 | `workshop.fetch off` |
| 介绍、网页和 README 里的图片 | 作者使用的图床 | 普通的图片请求 | 工坊介绍里的图片：`workshop.images off`（或 `workshop.fetch off`） |
| 合集：导入合集，以及打开“全部列表”时重新读取列表关注的合集 | `api.steampowered.com` | 合集 ID | 没有开关（取消关注该合集） |
| 添加订阅时，预览你粘贴的网页或 Git 仓库 | 那个网站；README 来自 `raw.githubusercontent.com`、`gitlab.com`、`gitgud.io` 或 `codeberg.org` | 地址；对 LoversLab 还有你的会话 | 由你粘贴 |
| 从 Git 网站或下载页下载 Mod | 那个网站，以及它让 RimArcho 去取文件的网站 | 地址；对 LoversLab 还有你的会话（从不发给别的网站） | 每次都由你发起 |
| 登录 LoversLab，以及在 Windows 上通过它自己的页面下载 | 该网站，在 RimArcho 内的浏览器窗口里打开，包括页面自己加载的内容 | 你在页面里输入的内容；RimArcho 把会话加密保存在你的电脑上 | 由你打开 |
| RSC（RimArcho Steam Connector）下载、校验和版本历史 | GitHub（首次获取组件）、Steam 及其内容服务器，匿名登录 | 工坊 ID、版本清单和文件块请求 | 选择 SteamCMD 引擎停用 RSC |
| RSC 账号下载、合集修改 | Steam | 登录凭据、条目 ID 和请求的合集操作 | 逐次确认；可选用 Windows 当前用户加密保存登录，`archo workshop forget-login` 删除本机记录 |
| 订阅、下载 Mod 或游戏 | SteamCMD 和 Steam 客户端（它们自己连接 Valve）；`api.steampowered.com` | 工坊 ID；使用账号时的 Steam 账号名（密码只输入到你电脑上的 SteamCMD 窗口，RimArcho 不发送它） | 每次都由你发起 |
| 创意工坊投票和 Steam 收藏：查看、投票、添加或移除 | 正在运行的 Steam 客户端，用其中登录的账号 | 工坊 ID 和你的选择 | 由你打开 |
| 把你的 Mod 发布到创意工坊 | 正在运行的 Steam 客户端，用其中登录的账号 | Mod 的文件、预览图和页面资料；新条目默认只有你自己能看到 | 每次都由你确认 |
| 安装 SteamCMD、todds 或 RimArcho 更新 | Valve 的 SteamCMD 下载、GitHub（更新还有蓝奏云） | 不含你的信息 | 每次都由你发起；只有选了网络测试版时，自动检查才会下载 RimArcho 更新（包括切回正式版），并在退出时安装：`updates.auto off` |
| GitHub 需要[换一条线路](#每日使用计数)时的诊断，仅在你打开“网络备用线路”时 | 反馈中转站 | 哪一类 GitHub 地址、试过哪些线路、各自结果如何；不含编号和地址 | `network.fallback off` |
| 平常的网页、文件和 Mod 下载的抽样记录，仅在你打开[改善网络连接](#改善网络连接)时 | 反馈中转站 | 见下文 | `network.research off` |
| “诊断 › 检查”超过 30 秒时的耗时：你点“发送”时，或针对当前版本会发送的数据种类选过“总是发送”时，不再询问，每天最多一次（新版本增加数据种类时会重新询问） | 反馈中转站，作为一条评论加到一个**公开的** GitHub issue | RimArcho 版本、系统、游戏版本、启用和已安装的 Mod 数、每一步的耗时（包括启动检查进程和窗口之后的处理）、读取了多少个 Def 文件和多少字节以及各用多久（最慢的一个文件只发耗时和大小，不发文件名）、检查用的 CPU 时间、检查期间电脑睡眠了多久和 RimWorld 是否在运行、是首次检查还是重复检查、最慢的 10 个补丁操作和 5 个 DLL 及其 Mod 的 packageId 和创意工坊 ID、操作的类名、XPath 和 Mod 文件夹内的补丁文件、CPU 型号和线程数、内存、SSD 还是 HDD；不含本机路径、用户名或账号（询问时可以在“发送的内容”里查看原文） | `feedback.timings off` |
| 反馈报告，或对它的补充 | 反馈中转站，它会建成一个**公开的** GitHub issue（补充则是一条评论） | 你写的内容、你留的联系方式（不放进 issue），以及你勾选的信息：版本、系统、启用的 Mod、日志错误、隐去用户名的路径；补充时还有报告编号和回复令牌 | 你看过内容并点发送 |
| 写功能建议时列出已有建议，以及你给的 +1 | 反馈中转站 | 不含你的信息；+1 时是那条建议的编号 | 没有开关；+1 由你点击 |
| 查询或删除中转站在你编号下保存的内容 | 反馈中转站 | 你的随机编号 | 由你发起 |
| 导入 Rentry 列表 | `rentry.co` | 页面 ID | 由你发起 |

在 Windows x64 上，RSC 是下载工坊 Mod 的首选方式。只有打开了“改善网络连接”并且代理设为系统代理，它才能工作；它不会替你打开这两项。其他情况下，以及 RSC 没能完成的部分，RimArcho 使用 SteamCMD。

### 每日使用计数

为了知道有多少人在用 RimArcho、用哪些版本和语言、有没有继续用，窗口或 `archo tui` 开着时，RimArcho 每天发送一条很小的记录。发送前你会在首次使用引导（或之后询问的提示卡片）里选择开或关；命令行和 `archo mcp` 从不发送这项计数，AI agent 也不能把它打开。

- **开关**是**网络备用线路**（设置 › 账号与网络 › 网络，或 `archo config set network.fallback on`、`off`）。打开它同时意味着三件事：连不上 GitHub 时，RimArcho 会尝试其他线路；发生这种情况时发送诊断；每天发送使用计数。关闭则三项都停止。计数没有单独的开关。
- **从旧版本升级**时，你原来的选择不变：开的仍开，关的仍关。如果你从没选过，RimArcho 仍会尝试其他线路连接 GitHub，但不发送诊断；只有你以前同意过计数时，计数才会继续。在你做出选择之前，`usage.ping off` 仍可关掉这项计数。
- **编号**：第一次时在你电脑上随机生成。它不是你的 Steam 账号，也不是你电脑或你本人的名字。它用来让一份安装每天算一次，并在下次被认出来。分享公开的 Mod 信息用同一个编号；计数开着时，“改善网络连接”的连接测试也用它。除此之外没有别的功能发送它。
- **发送的内容**：这个编号、RimArcho 版本和是否预发布版、窗口还是 TUI、Windows 10、11、Linux 或 macOS、界面语言（以及它是否跟随系统）和系统语言、各游戏配置的游戏版本。不含 Mod、列表、路径、存档、账号或硬件信息。“网络备用线路”下的“发送的内容”可以看到下一条记录的原文。
- **中转站保存什么**：每个编号每天一行，保留 180 天；之后只留不带编号的总数。和任何连接一样，它能看到你的 IP 地址，只用来限制同一地址每天最多 50 条；地址和它的哈希都不和计数一起保存。
- **回退诊断**只在一次 GitHub 请求需要换线路之后发送，RimArcho 的任何程序都可能发送，包括命令行和 `archo mcp`。内容是：哪一类 GitHub 地址（例如 API 或下载）、哪一类请求、试过哪些线路（直连、代理、哪个镜像）、各自停在哪一步和大致用时，以及你的系统语言是不是简体中文。不含编号、网址和文件名。中转站把它计入每日总数，保留 30 天。
- **你能做的**（设置 › 账号与网络 › 隐私，“你的编号”，或 `archo usage`）：查看中转站在你编号下保存的计数和 Mod 信息条数（`archo usage held`）、一次删掉全部，包括连接测试（`archo usage forget`）、换一个新编号（`archo usage reset-id`），旧编号下的内容到期后自行删除。关掉自动检查（`updates.auto off`）时也不会发送计数。
- **分享公开的 Mod 信息**是另一个单独的选择，默认关闭，只有你打开才会发送（设置 › 账号与网络 › 隐私，“分享公开的 Mod 信息”）。它帮其他玩家补全社区数据库：创意工坊物品声明的 packageId，以及翻译包翻译的是哪个 Mod。只含创意工坊编号、packageId 和语言，每天最多 5 条，用同一个编号发送，所以中转站能知道你这份 RimArcho 有其中哪些物品。保存 180 天，`archo usage forget` 会和其他记录一起删除。每一条进入 RimArcho 的数据之前，我都会先对照创意工坊核实。

### 改善网络连接

它帮我弄清连接在哪里失败、怎样连接更好，尤其是在中国大陆。默认关闭，只有你打开才会进行（设置 › 账号与网络 › 隐私，或 `network.research`）；AI agent 不能把它打开。如果你在旧版本里打开过，它会保持打开，并且现在测得更多：网页和文件的抽样、GitHub 和 GitGud 的测试，以及编号、地区和运营商都是新增的。

它测三样东西：

- **连接测试**，只在窗口或 `archo tui` 打开、并且没有使用代理时进行。RimArcho 每天抽一次签：平时是十分之一的机会，当天 GitHub 需要换线路时是二分之一。测过一次之后，7 天内不再测。它会尝试用几种方式连接反馈中转站、我在北京的服务器和 GitHub（取一个公开文件的前 16 KB，最多五次，在后台最长 14 分钟），并问一次 `gitgud.io` 能不能连上。
- **你平常操作的抽样**，命令行和 `archo mcp` 也包括在内：网页、文件、图片、Mod 下载和 Git 检查中抽五分之一；完成的安装或更新、RSC 操作、连通检查、Git 克隆和更新则每次都记。合计每天最多 6 条，至少间隔一分钟。每条记录 RimArcho 版本、是哪个网站（GitHub、GitLab、GitGud、LoversLab 或 Steam）、哪一类操作、结果如何，以及大致用时、大小和速度。对 RSC 还有登录用时和换过几次服务器。
- **SteamCMD 下载**，命令行和 `archo mcp` 也包括在内：每天最多 6 条。每条记录 SteamCMD 是匿名登录还是用账号登录（不含是哪个账号）、大致多少个 Mod 和多少数据、每一步用时、怎样结束，以及用了哪一类、哪个地点的 Steam 内容服务器。

**发送的内容**都只是大致的档位，例如“不到 3 秒”，另有连接类型（IPv4 或 IPv6、HTTP 版本）和你的系统语言是不是简体中文。连接测试还会说明结果经哪种方式发出、此前有几次结果没能发出。不含 Mod、文件名、网址、账号或 IP 地址。抽样和 SteamCMD 记录不带编号。

**只有连接测试可能带上你的编号**，而且只在每日使用计数开着时。这时中转站还会记下国家、地区和网络运营商，它们由你的 IP 地址推算得出，IP 地址本身不保存。计数关着时，这些都不保存。GitGud 测试从不带编号。

**中转站保存什么**：每日总数保留 30 天；带编号的测试每次一行，也保留 30 天。`archo usage forget` 会删除这些行；`archo usage held` 不会列出它们。

**要停止**，把它关掉即可，正在进行的测试也会停止。`updates.auto off` 也会让它全部停止。RSC 需要这个开关，关掉后工坊下载改用 SteamCMD。`archo network research <文件>` 手动测试一次，只保存到文件；`archo network research send <文件>` 发送那个文件，不带编号。

**怎样连接。** 默认走 Windows 代理（`network.proxy`：`system`、`off` 或代理地址）。GitHub 请求失败时会改走公共 GitHub 镜像（`gh-proxy.com`、`gh.monlor.com`、`ghm.078465.xyz`），镜像能看到所请求的 GitHub 地址。RimArcho 更新的校验值和详细信息从不来自镜像；最多是在连不上 GitHub 时，由镜像告诉 RimArcho 最新版本号。`network.github_mirror off` 可关闭镜像，`network.fallback off` 也可以，除非你自己设置了镜像。请求失败且没有设置代理时，RimArcho 会试探你本机（127.0.0.1）上常见的代理端口。

连不上反馈中转站时，RimArcho 会尝试用几种方式发送反馈报告，其中可能包括向 `cloudflare-dns.com` 或 `dns.google` 查询中转站的地址，它们只看到中转站的名字。仍然不行时，反馈报告、可疑 Mod 举报、Mod 信息和连接测试会经过我在北京的服务器，它只负责转交，不留副本和日志。`network.fallback off` 可停止这种转交。

蓝奏云直接连接、不走代理；RimArcho 会回答它简单的防机器人校验（固定计算，不运行网页脚本），并且和读取你订阅的下载页时一样，发送浏览器的 User-Agent。SteamCMD、Steam 客户端和浏览器窗口使用它们自己的网络设置。你打开的链接交给你的浏览器。

游戏内 Mod [Archo Monitor](../README.zh-CN.md#archo-monitor) 没有任何联网代码：它只把日志写在你的存档旁边。RimArcho 不修改 Windows 设置，只读取注册表（代理设置、Steam 所在目录）。

**卸载**（设置里，或 `archo uninstall`）会先列出要移除的内容，并询问一次。它移除自己的链接、工具、数据和程序文件、它生成的 DDS 贴图，以及 `ModsConfig.xml` 里它自己的条目。Mod 的备份版本进回收站，除非你选择保留；整合包、存档和下载的游戏会保留，除非你另做选择。你的游戏、订阅的 Mod 和游戏自己的存档保持不动。卸载不会删除中转站保存的内容；需要的话请先运行 `archo usage forget`。
