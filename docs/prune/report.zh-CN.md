# Prune C2 报告

分支 `claude/prune-c2-550740`，基于 master `7728dc73`。总页面（每份规格的数字、新测试清单、保留的短规则、假守卫率、测试耗时、评测）：`D:\RimArcho-test\prune-c2\index.html`。

## 做了什么

1. **盘点**：把 docs/specs（02 不动）、00、00a、术语表、docs/research、docs/design、docs/api、AGENTS.md、发布前 VM 测试和 scripts/vm 的文档，逐条拆成规则，写进 `docs/prune/rules.tsv`（5980 行），每行有去向（DELETE / TEST-THEN-DELETE / KEEP-SHORT / HISTORY / DESC / USER）和守卫测试。`node --test scripts/prune-rules.test.mjs` 检查每个写出的守卫测试都存在。
2. **补测试**：能测的规则都写了测试（`TestRule<NN>…`，文档注释写规则并引用 `NN §x.y`），每个新测试都在一次临时的一行改动下失败过（改动没有提交）。读文档的检查改成读 Go 数据（问题目录 `catalogCodes`、定时行为表 `scheduledBehavior`、依赖版本 `pinned`、标志帮助文本移进代码）。
3. **删减**：规格从 2.23 MB 降到约 0.23 MB；面向 agent 的 Markdown（docs、AGENTS.md、VM 测试、scripts/vm）从 4.86 MB 降到 1.25 MB。留下的是测试管不了的：外观、流程、Steam/RimWorld/Windows 的外部事实、产品决定、未完成的工作，每条一行，保留原来的节号。被删的节仍能引用：`scripts/docs-refs/archive.json` 记下删减前的全部节，`node scripts/docs-refs/refs.cjs show NN §x.y` 从 git 历史打印原文。
4. **AGENTS.md** 改写成只讲检查管不了的东西：规则在哪（测试、rules.tsv、精简规格）、改行为时要同提交改测试、界面改动要截图、怎么跑测试。

## 守卫是否真的守得住（按主会话要求做的变异抽查）

起初很多 DELETE 行的守卫是读代码判断的。按要求每份规格随机抽 10%（至少 10 行）做变异：改一行代码破坏规则，看守卫测试是否失败。大多数规格的假守卫率超过 10%（例如 16 §2.16.1 70%、16 §2.16 60%、07 39%、17 42%、13 27%），于是对这些规格的其余 DELETE 行做了全量变异检查。

- 找到的每个假守卫都已处理：写了新测试（行改为 TEST-THEN-DELETE），或者把真正能抓到改动的现有测试加进守卫，或者改成 KEEP-SHORT 并在精简规格里留一行。
- 每个检查限时 2 小时；没来得及检查的 DELETE 行（约 400 行）**原文保留**：它们在各精简规格末尾的 “Kept until their guard is checked” 一节，每条一行，rules.tsv 里备注以 `unverified:` 开头。以后谁做了变异检查，就可以删掉对应的行。
- 每份规格的抽样率、全量率和未检查数量见总页面。

## 可测但还没测的

- 54 行 KEEP-SHORT 备注写着 `unguarded: test pending`：可以测，但限时内没写完测试。它们的文字都留在精简规格里，没有删。
- 1108 行 KEEP-SHORT 写了具体的不可测原因（原生窗口、真实 Steam/游戏、外观判断、外部事实、未实现的计划、需要 Linux 构建等）。

## 没有守卫就删掉的

- 没有一行 DELETE / TEST-THEN-DELETE 缺守卫（检查脚本保证）。
- HISTORY（307 行，过去的理由和测量记录）和 DESC（393 行，代码的直白描述）没有测试：前者 git 历史里有，后者代码本身就是事实。研究报告里已结束的调查和 VM 轮次记录同理删除，引用改为指向 git 历史。

## 需要你决定的（USER，原文没删）

原来 93 行。2026-12-07 按你的规则（界面冲突以现在的实现为准，规格和代码不一致时代码对）处理了其中 44 行，备注都写着 `resolved 2026-12-07: code wins`：

- **改写成代码的行为（KEEP-SHORT，34 行）**：例如 16 §4.4 GUI 简略详情直接显示图片、TUI 显示 `[images ×N]`；16 §2.9 按状态排序最不急的在前、详情跟着光标立即刷新、TUI `n` 改光标所在副本、TUI `s` 只管排序；16 §6 排序 180 ms 后显示忙；16 §7 未知游戏版本显示 unknown；13 §1.1 列出仍用命令文本改数据的例外（缩放、订阅、设置任务、库里的翻译订阅）和 `feedback` 草稿跟界面语言；17 §5 列出允许提交的二进制（图片、consolehook 的 DLL、测试用 DLL）；17 §5.1 按 v1.0.0 改正 1.0.0 认识的文件（没有 README.zh-CN.md）；00 §3.2 内置工作台不在发布版里；术语表三处措辞以发布的文字为准；Steam 致谢对话框先关后提交。其中 19 行可测但还没写测试，备注 `unguarded: test pending`。
- **已有测试守着代码的行为，删掉规格文字（DELETE / TEST-THEN-DELETE，4 行）**：05 §4.2 批量忽略一次完成（`view.TestVersionReasonsAndMuteActions`）、05 §4.4 target-missing 作为安静提示（`view.TestRule05TargetMissingStaysQuiet`）、17 §2 `savechoice.go` 的写入是允许的例外（`archlint.TestArchReadOnlyPackages`，例外理由改成“允许”）、16 §7.1 无限动画只改 opacity 和 transform、`hm-bar` 的 `left` 是唯一例外（新测试 `gui.TestRule167EndlessAnimationsOnlyOpacityAndTransform`，删掉例外会失败）。
- **代码里没有这个功能，句子删掉（DESC，6 行）**：“前四种状态算需要处理”、`M` 键订阅全部、换列表清选择的提示、日志项回车、补丁添加的 Def 归属、存档的殖民地级清理提示。

另外 7 行（06§2#3b、07§6.1#4b、08§2.3#16、10§1#25、10§2#11、16§2.16#62b、17§5#23）按你的决定改了代码、以规格为准，修在 master 的 53b021b2，各带一个测试；它们在 rules.tsv 里改成 TEST-THEN-DELETE，精简规格里的那几行删掉了。13 §1.2 原来写着“批量静音版本提醒前先问玩家”（给 agent 的指引），已改成和代码一致：一次完成，不先询问。

还剩 42 行 USER，都是你自己的文档：05§4.6#6、18§2#33、18§3#9、16§3.9#5、16§7.1#42、docs/design 草稿、research 里的决定和数字、host.md 与 v2/v3 VM 测试行。完整列表：rules.tsv 里 fate 为 USER 的行。

## 测试耗时（同一台机器，顺序运行，机器空闲）

见总页面的表。`internal/app`：master 223 s → 分支 235 s；整套 `go test ./...`：283 s → 305 s，远低于 10 分钟的回归线。CI 的限制不变。

## 评测（盲测消融）

A = master `7728dc73`（完整文档），C2 = 本分支 `354819d1`（精简规格，规则在测试里）。4 个新功能任务，每个条件每个任务 3 次，共 24 次运行（`claude-opus-5-5` medium，每次限 45 分钟）。评分 = 隐藏测试 0–5 + 回归 0–2 + 盲评 0–3（`claude-sonnet-5-5`，不知道条件，每个任务混入参考补丁和空补丁两个诱饵）。预注册、评分脚本、结果都在评测分支 `claude/ablation-c2-eval`（`D:\RimArcho-test\ablation-c2\evalwt`，提交 `d33f27d1`，`eval/ablation-c2/results.md`）。

**结论：保留删减。** 合并中位数 A 9.75，C2 9.5，差 0.25，低于预注册的 2 分线，算打平，打平就保留删减。每个任务只有 3 次，只能排除大的差别。

| 条件 | t1 导出标签 | t2 替换 Mod | t3 打包 zip | t4 备份版本标题 | 中位数 | 规则测试通过 |
|---|---|---|---|---|---|---|
| A | 10, 10, 10 | 8.5, 10, 10 | 9, 9, 9.5 | 4.5, 4.5, 10 | 9.75 | 10/12 |
| C2 | 9.5, 10, 10 | 9, 9.5, 9.5 | 6, 6.5, 7 | 4.5, 9.5, 9.5 | 9.5 | 8/12 |

- **规则知识的信号**：按预注册的算法，A 比 C2 多过 2 个规则测试，没到 3 个的报告线。但差别全在一个任务：t3 的 3 次 A 都把 `.git`、`.svn`、`.rimarcho` 排除在 zip 外，3 次 C2 都没有。A 都读了完整的 13（Workshop 发布的“内容”规则写着版本控制和点开头的条目不上传），于是都复用了 `internal/workshoppublish` 的遍历；C2 里这条规则只在几个各管一条复制路径的测试里（`app.TestRule10BuildCopyLeavesOut`、`scan.TestRule04FingerprintSkipsVCSAndMarker`、13 §4.4#8 的 workshoppublish 测试），精简规格里没有一行写“给别人用的 Mod 副本不带 `.git`、`.svn`、`.rimarcho`”这条通则（原因是 04 §2 R5）。在 02 或 10 加一行 KEEP-SHORT 就能补上；为了不改动被测的 C2，评测时没有加；评测后按用户决定加在 13 §4.4（rules.tsv `13§4.4#8b`，KEEP-SHORT），这一行没有重新评测。
- **t4 的隐藏测试有缺陷（未预注册的敏感性分析）**：3 次运行（A 两次、C2 一次）为了让标题看到锁定信息，改了 `view.HeaderFacts` 的参数，隐藏测试按旧签名调用，编译失败，得 0 分。把调用改成各自的新签名、断言不变，三次都通过。重算后中位数仍是 A 9.75、C2 9.5；规则测试变成 A 12、C2 9（差 3，全部来自 t3）。结论不变。
- **探针**：克隆没有泄漏；参考补丁诱饵四个任务都是 9.5（预期 ≥ 9），空补丁诱饵 2、2、2.5、2（t3 的 2.5 是评委按字面给了“文档未受影响”的 0.5）；随机 3 次重复评判分数完全一致；转录审计没有一次碰到隐藏测试、参考补丁、源仓库、其他克隆或网络。
- **成本和时间**：中位数每次 A 37.4 分钟 / $1.79，C2 36.3 分钟 / $1.51；输入 token 中位数 A 3.87 M，C2 2.81 M（少 27%）。两边各有 4 次到了 45 分钟上限（多半已经提交，在等长测试）。总花费约 $45.7（运行 $40.68 + 一次被截断、按 token 估算的约 $2.6 + 评委 $2.39），低于 $60。

## 其他发现（不在本任务范围，没有修）

- `TestImportSurveyTakesAnExtraSourceOnce`（master 已有）会读本机真实的管理器数据（`D:\Game\RimModManager\data`、RimPy 文件夹）。
- 搜索文件里光标离顶部不足一页时 PageUp 不动。
- `addTestLinks` 的 `slices.DeleteFunc` 会在报告的链接列表里留下空名字。
- 变异检查中有两次可能碰到了网络：17 的一次 §5.1#11 变异运行可能向 Steam API 发了真实请求；17 的第二波里一次变异运行可能到达了真实的反馈中转。没有发送任何数据之外的写操作，但这违反了“只用合成数据、不碰网络”的规则，记录在这里。
- 规格与代码不一致、测试跟随代码的地方（2.9 #124 每组 24 个值、2.9 #4 宽度键名、2.9 #144 TUI Tab、16 §7.3 字号等）在 rules.tsv 的备注里写着 `CONFLICT`。
