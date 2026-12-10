# Glossary

Recurring terms, Chinese to the English the documentation, the CLI and MCP use. Quote the interface's own English text only for a control or page. The interface's wording in every language is checked by the `TestRuleGL*` tests (internal/l10ndata, internal/view) and `view.WordingProblems`; translations are the JSON files under [internal/l10ndata/locale/](../internal/l10ndata/locale/). Chinese is allowed here as an exception (`source_language_test.go`).

Interface names that differ from the documentation term: identity question = for you to confirm; Lineage = copies of the same mod; Instance = this one / another copy; source = mod folders; plan = list; environment = Game Config; inventory = mod library.

## Shipped wording that differs from the tables

The shipped texts are correct (decided 2026-12-07); the tables give the usual term.

- Japanese says ゲーム設定 rather than ゲーム構成 for Game Config in two texts (the open-list or Game Config changed notice; the oversized Player.log of this Game Config).
- Besides rescan (`重新扫描`) and check again (`重新检查`), the interface says read the mods (the first-run step), check the files again (TUI key help) and scan again (RimCrow import).
- The first-run texts say Mod settings (`Mod 设置`) in "saves and Mod settings" and the own/shared saves explanation; elsewhere the game's own name for its Mod options window is used.

## Traditional Chinese

The Traditional Chinese interface (`zh-TW`) says the tables' terms in Traditional script with Taiwan's usage, not a character-for-character copy: `檔案` (file), `資料夾` (folder), `設定` (settings), `預設` (default), `載入` (load), `清單` for a list (`Mod 清單`), `欄` for a table column and `列` for a row, `復原` (undo), `套用` (apply), `「」` quotes. RimArcho's own names keep zh's words: `遊戲配置`, `備份庫`, `能不能跑`, `整合包`, `Mod 選項`, `Mod 庫`. Steam's and the players' words: `創意工坊`, `收藏集` (collection), `存檔`, `前置`, `補丁`. `TestTraditionalChineseWording` rejects Simplified characters and the mainland terms in `internal/l10ndata/testdata/zh-TW-not.txt`.

## Environments and scanning

| 中文 | English |
| --- | --- |
| 包名 | package ID |
| 本地副本 | local copy |
| 变更事件 | change event |
| 别名位置 | alias location |
| 出身标记 | origin marker |
| 待确认项 | identity question |
| 对账 | reconciliation |
| 工坊 | Workshop |
| 工坊编号 | Workshop ID |
| 共用来源 | shared source |
| 官方来源 | official source |
| 后补订阅 | subscribe after downloading |
| 游戏版本 | game installation |
| 游戏配置 | environment |
| 游戏目录 | game folder |
| 环境来源 | environment source |
| 快照 | snapshot |
| 来源 | source |
| 来源重新绑定 | source rebinding |
| 墓碑 | tombstone |
| 目录角色 | directory role |
| 内容集合 | content set |
| 内容指纹 | content fingerprint |
| 谱系 | lineage |
| 扫描 | scan |
| 身份合并 | identity merge |
| 实例 | instance |
| 备份库 | lock library |
| 退避 | backoff |
| 退役来源 | retired source |
| 相对路径 | relative path |
| 预置 | pre-seed |
| 增量扫描 | incremental scan |
| 真实路径 | real path |
| 主实例 | primary Instance |

## Plans and sorting

| 中文 | English |
| --- | --- |
| 版本历史 | version history |
| 保存修改 | save changes |
| 不兼容 | incompatibility |
| 撤销 | undo |
| 撤销栈 | undo stack |
| 当前方案 | current plan |
| 方案 | plan |
| 方案编辑器 | plan editor |
| 方案条目 | plan entry |
| 放回列表 | put back |
| 放进暂存 | stage |
| 分享码 | share code |
| 更新锁定版本 | update the locked version |
| 跟上合集 | sync with a collection |
| 跟着合集 | follow a collection |
| 工作区 | workspace |
| 规则来源 | rule source |
| 环路 | cycle |
| 回到旧版 | checkout |
| 交接 | handoff |
| 交接锁 | handoff lock |
| 加载顺序 | load order |
| 解除锁定 | unpin |
| 可选依赖 | optional dependency |
| 列表 | list |
| 强连通分量 | strongly connected component |
| 强约束 | strong constraint |
| 前置依赖 | dependency |
| 切换版本 | swap |
| 启用 | enable |
| 启用集合 | enabled set |
| 取消关联 | unlink |
| 弱约束 | weak constraint |
| 上游 | upstream |
| 社区规则 | community rule |
| 备份版本 | locked version |
| 锁定这个版本 | pin |
| 替代规则 | replacement rule |
| 停用 | disable |
| 拓扑排序 | topological sort |
| 未保存 | unsaved |
| 未启用 | disabled |
| 写入游戏 | write to the game |
| 写入者 | writer |
| 依赖 | dependency |
| 硬约束 | hard constraint |
| 已启用 | enabled |
| 用户规则 | user rule |
| 载入外部修改 | load outside changes |
| 保留我的列表 | keep my list |
| 用游戏里的列表 | use the game's list |
| 暂存 | staging |
| 置底 | bottom tier |
| 置顶 | top tier |
| 重做 | redo |
| 自动排序 | automatic sorting |

## Facts and analysis

| 中文 | English |
| --- | --- |
| 版本视图 | version view |
| 补丁操作 | patch operation |
| 补丁链 | patch chain |
| 补丁落空 | patch with no match |
| 程序集 | assembly |
| 错误簇 | error cluster |
| 错误源 | error source |
| 调用链 | call chain |
| 定义 | Def |
| 定义继承 | Def inheritance |
| 堆栈帧 | stack frame |
| 反编译 | decompilation |
| 方法签名 | method signature |
| 非语义文件 | nonsemantic file |
| 分析槽位 | analysis slot |
| 分析批次 | analysis run |
| 父定义 | parent Def |
| 观察与机会 | observed vs. chance |
| 归因 | attribution |
| 忽略问题 | ignore a finding |
| 交叉引用 | cross-reference |
| 类型定义 | type definition |
| 日志归因 | log attribution |
| 声明 | declaration |
| 生效目录 | effective directory |
| 生效内容 | effective content |
| 生效文件夹 | effective folder |
| 事实 | fact |
| 事实集 | fact set |
| 事实视图 | fact view |
| 守卫 | guard |
| 推断 | inference |
| 问题 | finding |
| 问题代码 | finding code |
| 问题目录 | finding catalog |
| 严重性 | severity |
| 证据 | evidence |
| 证据来源 | evidence source |
| 置信度 | confidence |

## Interface

| 中文 | English |
| --- | --- |
| 变化记录 | change history |
| 侧栏 | sidebar |
| 订阅与更新 | subscriptions and updates |
| 反馈中转 | feedback relay |
| 发丝线 | hairline |
| 分段控件 | segmented control |
| 分隔缝 | splitter |
| 光学对齐 | optical alignment |
| 后台任务 | background tasks |
| 兼容模式 | compatibility mode |
| 角标 | badge |
| 焦点 | focus |
| 聚焦键 | focus key |
| 空状态 | empty state |
| 库存 | inventory |
| 眉题 | eyebrow |
| 面包屑 | breadcrumbs |
| 命令面板 | command panel |
| Mod 选项 | Mod settings |
| Mod 库 | Mod library |
| 能不能跑 | Can it run |
| 强调色 | accent color |
| 启动页 | Launch |
| 全屏详情 | full-screen details |
| 上次运行 | last run |
| 上次运行的报错 | errors from the last run |
| 首次引导 | first-run guide |
| 树形引导线 | tree guide |
| 微光 | shimmer |
| 详情栏 | detail column |
| 行高 | row height |
| 悬停提示 | tooltip |
| 虚拟列表 | virtual list |
| 续行 | continuation line |
| 需要处理 | needs attention |
| 无法启动 | cannot start |
| 启动前处理 | handle before launch |
| 可能报错 | may cause errors |
| 游戏日志 | game log |
| 预览 | preview |
| 占位骨架 | skeleton |
| 最近变化 | recent changes |

## Launch, packs and textures

| 中文 | English |
| --- | --- |
| 编译整合包 | build a pack |
| 部署链接 | deployment link |
| 持久台账 | persistent ledger |
| 存档 | save |
| 存档读取 | save reading |
| 独立存档 | own saves |
| 峰值内存 | peak memory |
| 符号链接 | symbolic link |
| 功能型 Mod | functional Mod |
| 共用默认存档 | shared default saves |
| 回收站 | recycle bin |
| 精简贴图 | texture slimming |
| 链接部署 | link deployment |
| 没碰过的内容 | unused content |
| 目录联接 | directory junction |
| 内存校准 | memory calibration |
| 内容目录 | content catalog |
| 启动 | launch |
| 启动参数 | launch arguments |
| 启动记录 | launch record |
| 轻包 | light pack |
| 入链 | inbound link |
| 私有字节 | private bytes |
| 贴图 | texture |
| 贴图优化 | texture optimization |
| 退订残留 | unsubscribed residue |
| 完整包 | full pack |
| 显存 | video memory |
| 隐藏的 Mod | hidden mod |
| 用户数据目录 | user data directory |
| 游玩回顾 | playthrough review |
| 预转换 | pre-conversion |
| 载入预算 | loading budget |
| 占用统计 | resource-usage statistics |
| 整合包 | pack |
| 直接启动 | direct launch |

## Saves

| 中文 | English |
| --- | --- |
| 翠象 | Aprimay |
| 赫象 | Jugust |
| 素象 | Decembary |
| 荼象 | Septober |

## Testing and VM

| 中文 | English |
| --- | --- |
| 测试轮次 | test round |
| 测试驱动 | test driver |
| 代理键 | surrogate key |
| 动作可达性台账 | action-reachability ledger |
| 合成数据 | synthetic data |
| 回归测试 | regression test |
| 阶段标记 | phase marker |
| 就绪边界 | readiness boundary |
| 跨版本共用 | sharing across versions |
| 冷启动 | cold start |
| 前缀压缩 | prefix compression |
| 情景 | scenario |
| 驱动 | driver |
| 实测基线 | measured baseline |
| 数据库迁移 | database migration |
| 虚拟机 | virtual machine (VM) |
| 验收 | acceptance |
| 预热 | warm-up |
| 证据文件 | evidence file |
| 整数键 | integer key |
| 真实数据 | real data |

## Corpus and Archo

| 中文 | English |
| --- | --- |
| 标注集 | labeled dataset |
| 错误范式 | error pattern |
| 对象引用 | object reference |
| 堆栈形状 | stack shape |
| 范式 | pattern |
| 范式库 | error pattern library |
| 覆盖率 | coverage |
| 工具层 | tool layer |
| 归一化 | normalization |
| 回退范式 | fallback pattern |
| Mod 特定范式 | Mod-specific pattern |
| 模型提供方 | model provider |
| 内置助手 | built-in assistant |
| 评测集 | evaluation dataset |
| 权限边界 | permission boundary |
| 去重 | deduplication |
| 任务授权 | task authorization |
| 日志语料 | log corpus |
| 通用范式 | generic pattern |
| 图片识字 | optical character recognition (OCR) |
| 消息模板 | message template |
| 修法 | fix |
| 修法证据 | fix evidence |
| 修改类工具 | mutation tool |
| 语料 | corpus |
| 语义接口 | semantic interface |
| 诊断路线 | diagnostic route |
| 只读工具 | read-only tool |
