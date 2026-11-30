// The zh sample for the round 2 drafts (?lang=zh): long Mod names and long action labels,
// to see what one line holds. Example data only.
const ITEMS = {
  dup: ["Mods/ 里有两份“HugsLib 核心框架库(非官方 1.7 续更版)”", "游戏只加载第一份,并可能重置列表。", ["把较旧的一份移入锁定库"], "读自 Mods 文件夹"],
  dep: ["“原版家具扩展 - 中世纪与王室套件(汉化整合)”需要“原版扩展框架”", "“原版扩展框架”已安装但未启用;游戏会把列表重置为只有 Core。上次运行有 12 条错误来自这里。", ["启用“原版扩展框架”并排到正确位置"], "Mod 作者声明"],
  inc: ["“战斗扩展 Combat Extended(1.7 测试分支)”与“简易战斗系统 Yayo's Combat 3 续更版”不能同时启用", "“战斗扩展”的作者把“简易战斗系统”列为不兼容。", ["停用“简易战斗系统 Yayo's Combat 3 续更版”", "停用“战斗扩展 Combat Extended(1.7 测试分支)”"], "Mod 作者声明"],
  patch: ["“温馨灯具合集”有一部分在没有“灯具核心”时不生效", "它的补丁没有找到要改的内容。上次运行记录了同样的失败。", ["启用“灯具核心”"], "上次运行见过"],
  order: ["7 个 Mod 顺序不对", "作者声明了哪些 Mod 要先加载;排序可以修好。", ["自动排序"], "Mod 作者声明"],
  ident: ["Mods/ 里的“Rimefeller 石油化工(个人修改版)”是创意工坊的 1127530465 吗?", "除了 About.xml,它的文件与创意工坊那份一致。", ["是,同一个 Mod", "不是,另一个 Mod"], "逐个文件比对"],
  ver: ["14 个 Mod 没有标注 1.7", "它们可能仍然能用;作者还没有标注 1.7。", ["查看列表"], "Mod 作者声明"],
  patch2: ["“整洁道路”的一个补丁找不到要改的内容", "“地形核心”改了它要找的名字。还没有在运行中见过。", ["查看补丁"], "由文件推断"],
  combo: ["“监狱劳动 Prison Labor”和“仿生义体扩展包”经常一起出错", "见于共享日志:工作标签页的空引用。看到这类错误时停用其中一个。", ["停用“监狱劳动 Prison Labor”", "停用“仿生义体扩展包”", "先忽略"], "共享日志,第 47 周,游戏 1.7"],
  obs: ["“农场补丁合集”很可能需要“Dubs 卫生系统”", "它没有声明,而已启用的 Mod 里没有它要找的内容。", ["订阅“Dubs 卫生系统”", "先忽略"], "共享日志,第 47 周,游戏 1.7"],
  parent: ["“整洁储物”继承的货架在“储物核心”里已经没有了", "父 Def 缺失,它的 6 个货架不会加载。", ["查看这些 Def"], "读自 Mod 文件"],
};
const CMP = { combo: ["两个都启用", "只启用一个"], obs: ["没有它", "有它"] };

export function apply(T, DATA, TIERS) {
  Object.assign(T, {
    toHandle: " 项要在开玩前处理", ready: " 可以开玩", listFine: " 列表没有问题",
    checking: "正在检查 Mod 文件", stale: "上次检查后 Mod 文件有变化", failed: "文件检查没有完成",
    running: "游戏正在运行", saveLoses: " 列表可以运行 · 你上次的存档会丢失内容",
    willAsk: " 启动时会就 1 个 Mod 询问你", soFar: "(目前)",
    fix: (n) => "自动修复 " + n + " 项", again: "重新检查", now: "立即检查",
    nothing: "这个列表没有要处理的", choose: "选择", wrong: "这条不对", undo: "撤销", fresh: "新",
    shared: "共享日志", logged: (n) => "上次运行 " + n + " 条错误",
    save: "你上次的存档", openSaves: "在存档里打开", memory: "内存", can: "Mod 能做什么", see: "查看它能做什么",
    lastErr: (n) => (n ? "上次有 " + n + " 条错误" : "上次没有错误"), thisRun: (n) => "本次运行 " + n + " 条错误", openLog: "打开游戏日志",
    failWhy: "读取“仿生义体扩展包/Assemblies”时中断:文件被占用。列表本身的检查已完成。",
    runNote: "对列表的修改在下次启动时生效。",
  });
  ["无法启动", "启动前处理", "可能报错", "值得了解"].forEach((n, i) => { TIERS[i].name = n; });
  for (const it of DATA.items) {
    const z = ITEMS[it.id];
    if (!z) continue;
    [it.title, it.why, it.acts, it.ev] = z;
    if (it.cmp) it.cmp = it.cmp.map(([, pct, n], i) => [CMP[it.id][i], pct, n.replace(" logs", " 份日志")]);
  }
  if (DATA.done.dep) DATA.done.dep = ["已启用“原版扩展框架”", "“原版家具扩展 - 中世纪与王室套件(汉化整合)”需要它"];
  DATA.list = "主殖民地(1.7 长期档)";
  DATA.save = { ...DATA.save, name: "新来者 11 - 冬季前的最后一次存档", when: "11 月 28 日 21:40 加载",
    verdict: DATA.save.st === "ok" ? "能用这个列表加载" : "会丢失内容",
    chips: DATA.save.chips && ["列表里没有“原版扩展框架”", "2 个 Mod 比存档里的旧"] };
  if (DATA.mem.note) DATA.mem = { ...DATA.mem, note: "内存偏紧:关掉其他程序可以腾出空间。" };
  if (DATA.sec) DATA.sec = { ...DATA.sec, rows: DATA.sec.rows.map(([st, m], i) => [st, m === "Chat Bridge" ? "聊天桥接(直播互动)" : "加载器增强版", m === "Chat Bridge" ? "能向不常见的地址发送数据" : "能读取保存登录信息的位置"]) };
  DATA.run = { ...DATA.run, when: "11 月 28 日 21:51", groups: DATA.run.groups.map(([, n], i) => [["原版家具扩展 - 中世纪与王室套件(汉化整合)", "温馨灯具合集", "监狱劳动 Prison Labor"][i], n]) };
}
