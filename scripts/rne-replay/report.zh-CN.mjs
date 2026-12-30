export function printReport(result,split) {
  const line=console.log;
  const row=(...cols)=>line("| "+cols.join(" | ")+" |");
  const table=(...cols)=>{row(...cols);row(...cols.map(()=>"---"));};
  const range=([a,b])=>a===b?a:a+"–"+b;
  const w=result.workshop;
  line("# RNE · 离线策略评估\n");
  line("UTC "+result.start+" 至 "+result.end+"，从 "+split+" 开始按日期验证。最后一天可能未结束。单位为报告或操作，不是独立玩家。\n");
  const groups=Object.entries(result.policies).filter(([k])=>k.split("/").length===2);
  const accepted=groups.filter(([,p])=>p.trial).map(([k])=>k);
  line("**筛选结果：** "+(accepted.length?"值得继续对照："+accepted.join("、"):"没有提前启动备用路线的方案同时通过两个时间窗口。")+" 不自动修改客户端。\n");
  line("## 真实读取：提前启动备选路线有多少机会？\n");
  line("只评估时间窗口，不中断原请求。慢失败只含连接、DNS、TLS、响应头或响应体失败。慢成功仍应保留。10 秒是统一比较点，并非所有线上操作的超时。\n");
  table("来源","训练量","训练选择 ms","验证量","验证成功","慢成功","慢失败","结论");
  for(const [k,p] of Object.entries(result.policies)){
    const v=p.validation;
    row(k,p.grid[0].n,p.selected??"—",v.n,v.successes,p.selected?range(v.ok):"—",p.selected?range(v.failure):"—",
      !p.selected?"不选":!p.trial?(p.selected===10000?"未提前":"未通过"):"仅可试验");
  }
  line("\n训练阶段选最早满足条件的时间：至少 30 份、20 次成功，慢成功不超过成功的 5%，至少 3 次慢失败且多于慢成功。验证期重复检查。语言子组与总计重叠，不能相加。\n");
  line("### 验证集敏感性（慢成功 / 慢失败）\n");
  table("来源","250 ms","1 s","3 s","10 s");
  for(const [k,p] of Object.entries(result.policies))
    row(k,...p.checks.map(e=>range(e.ok)+" / "+range(e.failure)));
  line("\n这不是挽回次数：没有同时记录备用路径的结果，也没有响应头和正文分段配对。文件类只作描述，不建议重复下载。\n");
  line("## 同一目标的配对健康检查\n");
  table("采样:语言:左/右","训练仅左/仅右","验证两者成功","仅左","仅右","两者失败","缺测","训练首选","验证少试次数");
  for(const [k,{train:a,test:b,swap,saved}] of Object.entries(result.paired))
    row(k,a.left+"/"+a.right,b.both,b.left,b.right,b.neither,b.missing,a.n?(swap?"右":"左"):"—",a.n?saved:"—");
  line("\n相对左边先试、失败再试右边。仅比较两端均测过的样本，缺测不算失败。每类独立，不跨 ECH 降级。探测不是上传或下载，次数不代表耗时。\n");
  line("## 工坊实际读取\n");
  line("收到 "+w.total+" 份，成功 "+w.ok+" 份；含竞速信息 "+w.stats+" 份，"+(w.stats?"其中 "+w.unused+" 份启动网页但未采用。":"未采用率未知。")+"\n");
  if(Object.keys(result.notesPolicy).length){
    line("## 预热后更新日志策略（全期，按操作统计）\n");
    table("通道 / 语言 / 策略","样本","成功","至少 1 秒","启动网页","未采用网页","限流或冷却","复用");
    for(const [key,v] of Object.entries(result.notesPolicy))
      row(key,v.n,v.ok,v.slow,v.page,v.unused,v.limited,v.reuse);
    line("\n仅比较同一通道和语言的比例。上报可能缺失，不含未分组的旧记录。\n");
  }
  if(result.lab) {
    const l=result.lab;
    line("## 隔离实验：预热后首次查询更新日志\n");
    table("样本","网页延迟 ms","轮数","原网页启动","可能省去","结果不确定","旧失败","定时器增加 ms");
    const show=(k,x)=>row(k,x.ms,x.n,x.started,x.saved,x.uncertain,x.failed,x.extraWait);
    for(const e of l.grid)show("训练",e);
    show("验证 Host",l.host);show("验证 北京",l.bj);show("验证合计",l.validation);
    line("\n假设 RSC 耗时保持不变，只计已启动网页、RSC 成功且早于新阈值的案例。无法推断网页先赢或失败案例的另一条路线耗时。样本来自本地对照，不是玩家；训练与验证的构建不同。仅供下一轮实验。");
  }
  if(result.experiment) {
    const x=result.experiment;
    line("\n## 独立配对实验（实测，非模型估计）\n");
    table("策略","成功","复用","网页请求","未采用","中位 ms","最大 ms","含预热中位 ms");
    for(const [name,a] of [["现行",x.current],["候选",x.candidate]])
      row(name,a.success+"/"+a.n,a.reused,a.web,a.unused,a.median,a.max,a.total);
    line("\n同组耗时差中位数（候选减现行） "+x.medianDelta+" ms，含失败，不含预热。不同时间点网络状态可能不同，不能视为全体玩家收益。");
  }
}
