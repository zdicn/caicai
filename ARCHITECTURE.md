# 彩票概率统计工具 · 架构文档

- **项目代号**：caipiao
- **技术栈**：Go（后端）+ Vue 3 / TypeScript（前端）
- **文档版本**：v0.35（复式精确解码 + 缩水覆盖精确奖级分布 + 追号回本审计）
- **日期**：2026-12-24
- **状态**：已实现，单文件部署运行

---

## 0. 定位与边界

面向国内热门彩票开奖历史的**概率统计与可视化工具**：抓取/导入开奖数据，按彩种、球位与统计区间计算频率、遗漏、冷热、形态及随机性检验，并提供理论均衡组号与前向留样核验。

> **科学立场**：彩票各期独立同分布（i.i.d.），单注等概率。工具只描述历史分布、量化覆盖与成本，不做结果预测；任何选号法都不能改变单注中奖概率或每元期望回报率。

- **两大主题**：① 数据获取（§5）；② 数据分析（§6）。数据模型与领域规则为共用地基（§1–§4）。
- **5 彩种彼此独立**：`ssq` / `dlt` / `fc3d` / `pl3` / `qlc`，无跨彩种分析或联动；当前彩种是全局导航上下文。
- **无用户体系**：单机单人使用，无登录与权限模块。

---

## 1. 技术选型与部署

### 1.1 实际依赖

| 层 | 组件 | 用途 |
|---|---|---|
| 后端 | Go 1.27.3（`CGO_ENABLED=1`） | 单二进制、统计计算 |
| Web | Gin、zap | REST 路由、结构化请求日志、Recovery |
| 存储 | GORM + `gorm.io/driver/sqlite` / `mattn/go-sqlite3` | 本地 SQLite（`data/caipiao.db`），`lottery_code + issue` 唯一索引 |
| 配置 | viper | 默认值 + 可选配置文件 + 环境变量覆盖 |
| 文件 | `xuri/excelize/v2` | Excel 导入/导出 |
| 前端 | Vue 3 + TypeScript + Vite | SPA |
| UI / 图表 / 状态 | Element Plus / ECharts 5 / Pinia / Axios / Vue Router 4 | 工业仪表盘界面 |

### 1.2 部署形态（单文件）

`embed.go` 以 `go:embed all:web/dist` 内嵌前端产物，`go build` 产出单一 `caipiao.exe`，双击运行后访问 `http://localhost:8080`。`web/` 源码可独立构建，目录结构亦兼容前后端分离部署。

配置项（`internal/config/config.go`，环境变量优先）：

| 环境变量 | 默认 | 说明 |
|---|---|---|
| `CAIPIAO_PORT` | `8080` | 监听端口 |
| `CAIPIAO_DATA_DIR` | `<cwd>/data` | SQLite 数据目录 |
| `CAIPIAO_AUTO_UPDATE` | `true` | 每日定时抓取开关 |
| `CAIPIAO_AUTO_UPDATE_TIME` | `21:00` | 每日抓取时刻 |

---

## 2. 系统架构与分层

```
┌───────────────────────────────────────────────────────────────────┐
│                    浏览器 (Vue 3 SPA, 16 页)                       │
│   ① 数据获取：/data 导入/抓取/更新/完整性检查                      │
│   ② 数据分析：/dashboard + 12 个分析页 + 策略参数面板              │
└───────────────────────────────┬───────────────────────────────────┘
                                │ HTTP/JSON (REST /api/v1)
┌───────────────────────────────┴───────────────────────────────────┐
│                          Go 服务 (Gin)                             │
│  ┌──────────┐  ┌──────────────────┐  ┌─────────────────────────┐ │
│  │ handler  │→│ service           │→│ repository / SQLite     │ │
│  │ 参数绑定 │  │ 导入/抓取/调度    │  │ draws / lottery_configs │ │
│  │ 响应封装 │  │ 统计编排/缓存     │  │ fetch_logs              │ │
│  └────┬─────┘  └────────┬─────────┘  └─────────────────────────┘ │
│       │                 │                                         │
│  ┌────┴─────────────────┴──────────────────────────────────────┐ │
│  │ 纯领域层（零项目依赖，单一事实来源）                          │ │
│  │  internal/lottery 固定业务   │  internal/strategy 可变策略    │ │
│  └─────────────────────────────────────────────────────────────┘ │
│  ┌─────────────────────────────────────────────────────────────┐ │
│  │ internal/stats 纯函数统计引擎（输入 draws+balls+config，输出） │ │
│  └─────────────────────────────────────────────────────────────┘ │
└───────────────────────────────────────────────────────────────────┘
```

| 层 | 职责 | 约束 |
|---|---|---|
| `handler` | 参数绑定、校验、统一响应 `{code,message,data}` | 不含业务逻辑 |
| `service` | 业务编排、统计缓存读写、抓取调度 | 数据变更后按彩种失效缓存 |
| `repository` | SQLite CRUD、唯一索引去重 | 仅 SQLite 实现 |
| `stats` | 统计、检验、核验、赔率计算 | 纯函数、无 IO，可独立单测 |
| `lottery` / `strategy` | 固定业务 / 可变策略的单一事实来源 | 零项目依赖，不访问 DB/网络 |

**双层缓存**：后端 `internal/cache` 进程内存（默认不过期，数据变更按彩种 `InvalidateCode` 精确失效；键含 `lottery_code`、统计类型、参数指纹，含 `from/to/position/window/start_date/rounds/config`）；前端 Pinia `statsCache` 会话内存（并发请求去重，数据变更失效）。`GET /api/v1/stats/cache` 暴露命中率。

---

## 3. 固定业务：单一事实来源（`internal/lottery`）

只声明不随统计口径、界面或策略变化的客观规则。后端全链路与前端 `web/src/domain/lottery.ts` 从此派生。

| 文件 | 内容 | 对外 API |
|---|---|---|
| `specs.go` | 5 彩种球位、价格、官方计提、有效起点 | `All()` / `ByCode()` / `EffectiveFrom()` / `TicketPrice` |
| `prizes.go` | 声明式官方奖级表（`Matches` 命中条件 + 奖金 + 浮动标记 + 浮动假设） | `Judge()` / `RuleDesc()` / `PayoutTable()` / `PayoutOfRank()` / `BreakevenText()` |
| `odds.go` | 纯组合数学与两档复式口径 | `Comb()` / `TotalCombos()` / `TierAdds` / `PoolSizes()` / `TicketCount()` / `Cost()` |

### 3.1 彩种规格（现行 5 种，均 2 元/注）

| 彩种 | 代码 | 球位规格 | 官方计提 / 当期 | 有效统计起点 |
|---|---|---|---|---|
| 双色球 | `ssq` | 红球 6/33 + 蓝球 1/16 | 51% / 49% | — |
| 大乐透 | `dlt` | 前区 5/35 + 后区 2/12 | 51% / 49% | `2014-01-01` |
| 福彩3D | `fc3d` | 百/十/个位各 0-9 | 53% / 52% | — |
| 排列3 | `pl3` | 百/十/个位各 0-9 | 53% / 52% | — |
| 七乐彩 | `qlc` | 号码 7/30 + 特别号 1/30 | 50% / 49% | — |

大乐透 2007–2013 前区和值均值 97.38（理论 90，+10.9σ），2014 起恢复理论水平，故 `effective` 区间取 2014-01-01 起。

### 3.2 现行官方奖级

| 彩种 | 奖级数 | 固定奖常规奖金（元） | 备注 |
|---|---|---|---|
| 双色球 | 6 | 三~六等 3000 / 200 / 10 / 5 | 一、二等浮动 |
| 大乐透 | 7 | 三~七等 5000 / 300 / 150 / 15 / 5 | 2026-01-31 第 26014 期起由 9 级合并为 7 级（`5+0` 与 `4+2` 并三等奖、`4+0` 与 `3+2` 并五等奖）；奖池 ≥8 亿时固定奖上浮为 6666/380/200/18/7 |
| 七乐彩 | 7 | 四~七等 200 / 50 / 10 / 5 | 一~三等浮动 |
| 福彩3D / 排列3 | 单选 | 1040 | 位选型按位直选判定 |

判定与奖金表同源于 `prizes.go`，命中条件与奖金不可能各自漂移。`model.PredefinedLotteries()` 由 `lottery.All()` 转换生成。

### 3.3 复式档位口径

选号型：小复式 = 各球位 +1 码，大复式 = 各球位 +2 码；位选型：小复式 = 每位 2 码，大复式 = 每位 3 码。覆盖注数 `∏ C(m_i, k_i)`，成本 = 注数 × 2 元。前端 `web/src/domain/lottery.ts` 与后端同源。

---

## 4. 可变策略：参数化隔离（`internal/strategy`）

「怎么选号」的全部可调参数独立成域，**只影响组号生成与前向留样核验**；抓取、统计引擎、奖级赔率、缓存与图表代码不含任何策略常量。

| 层 | 位置 | 职责 |
|---|---|---|
| 后端领域 | `internal/strategy/config.go` | `Config`（16 项）、`Default()`、`Presets()`（5 组）、`Fields()`、`Normalize()`、query/JSON 解析 |
| 后端持久化 | `internal/strategy/store.go` | `data/strategy.json` 原子写入 + 内存生效配置；scheduler 每次冻结时实时读取，重启不丢 |
| 前端领域 | `web/src/domain/strategy.ts` | 同构类型、默认值、预设、元信息、字段钳制规则 |
| 前端状态 | `web/src/stores/strategy.ts` | 参数面板、预设切换、启动时以服务端 `active` 为准，改参即 `PUT` 同步并保留 localStorage 兜底 |
| 消费方 | `web/src/utils/recommend.ts`、`stats.VerifyWithConfig`、`service.LedgerService` | 只接收 `StrategyConfig` |
| 界面 | `Dashboard.vue`「策略参数设置」、`Verify.vue`、`Ledger.vue` | 即时调参，透传 `config` query 并影响前瞻台账自动冻结 |

**16 项参数（4 组）**：

| 组 | 参数 |
|---|---|
| 策略 | `strategy`（`theory` / `hot` / `cold` / `omit` / `random`） |
| 覆盖 | `pick_count`（1–20，默认 5）、`distinct_extra`、`diverse_weight_main`、`diverse_weight_extra` |
| 形态 | `sum_sigma`、`span_quantile_lo/hi`、`hyper_sigma`、`band_min_per`、`target_spread` |
| 抽样 | `weight_floor`、`candidate_count`（默认 160）、`shape_attempts`、`shape_penalty`、`pool_keep` |

**5 组预设**：`balanced`（理论均衡默认）、`tight`（窄形态约束）、`wide`（8 注宽覆盖）、`omit`（遗漏加权）、`pure_random`（纯随机对照）。

**接口**：`GET /api/v1/strategy/config` 返回 `default / active / presets / fields`；`PUT /api/v1/strategy/config` 支持完整或部分字段局部更新并持久化（未传字段保持当前值），已冻结台账记录不可覆写；`/api/v1/stats/verify` 支持 `config=<JSON>` 或扁平 query 覆盖，响应回显 `strategy_config`，缓存键纳入规范化配置指纹，不同策略不串缓存。

**理论依据与边界**：
- **单注去偏**：典型组合域由精确分布推导——和值 `μ=k(min+max)/2`、`σ=√(k(N-k)(N+1)/12)`；跨度 `P(span=s)∝(N-s)C(s-1,k-2)` 取 P10–P90；奇偶/大小用超几何 ±1σ，规避生日号/连号/全奇全偶等人为扎堆。
- **多注覆盖**：贪心最大化「新增主球位号码数 × `diverse_weight_main` + 新增副球位号码数 × `diverse_weight_extra`」；副球位去重（`distinct_extra`）使蓝球/后区/特别号跨注负相关，严格提高「至少一注中奖」的期级概率，但注级中奖率与期望中奖注数不变。
- **统计加权**（hot/cold/omit）仅作结构化对照，无预测力：独立抽样下一次概率不变。

---

## 5. 主题① 数据获取

### 5.1 数据源与管道

```
上传/抓取 → 解析(Parser) → 清洗(Cleaner) → 校验(Validator) → 去重(Dedup) → 入库(Repo)
```

- **手动导入**：CSV / Excel 上传，字段别名识别 → 预览映射 → 校验 → 入库，`raw` 字段保留原始行。
- **官方抓取**（`internal/fetcher`）：
  - 福彩 `cwl.gov.cn`：`findDrawNotice?name=<game>&issueCount=<n>`，返回 `red` / `blue`；
  - 体彩 `sporttery.cn`：`getHistoryPageListV1.qry?gameNo=<n>&pageSize=<n>`，返回空格分隔 `lotteryDrawResult`（大乐透前 5 后 2 拆分，排列3 三位合并），`pl3` 用 `gameNo=35`。
  - 兼容 PascalCase/驼峰字段、日期 `"2026-12-22(二)"` 正则提取；按实际位数自适应校验。
- **持久化**：全部落本地 SQLite，唯一索引 `lottery_code + issue` 去重；批量插入每批 100 行（回避 SQLite ~999 绑定变量上限）。

### 5.2 自动更新与回补（`internal/service/scheduler.go`）

| 触发 | 时机 | 说明 |
|---|---|---|
| `schedule` | 每日 21:00 | 后台循环，`auto_update_enabled` 开关 |
| `startup` | 服务启动 | 距最近成功抓取 > 6h 才补抓 |
| `manual` | 界面「立即更新全部」/ `POST /draws/auto/update` | 异步触发，前端轮询状态 |

- 共用 `DrawService.Fetch` 单飞锁；HTTP 失败退避重试 3 次（1s/3s/9s）；彩种间串行 + 800ms 间隔防限流。
- 每轮写 `fetch_logs`（触发方式/状态/新增数/最新期号/错误），每彩种保留最近 10 条；`GET /draws/auto/status` 返回内存态。
- **历史回补**（`POST /draws/auto/backfill`）：福彩单请求 1000 期，体彩 pageSize=100 翻页取满（上限 `auto_max_backfill=5000`）。
- **增量更新**：每次取最近 30 期（`auto_update_limit`），已存在期号自动跳过。

**当前库存**（`/api/v1/stats/scope` 实测）：`ssq` 1000 / `dlt` 2965 / `fc3d` 1000 / `pl3` 5000 / `qlc` 1000。

### 5.3 数据管理

列表筛选分页、单条/批量删除、按条件清空、CSV/Excel 导出、期号连续性/重复期号完整性检查；增删改后失效该彩种统计缓存。

---

## 6. 主题② 数据分析

### 6.1 球位口径与基础指标

`positionNumbers(draw, position, balls)` 按球位规格解析：主球位取 `Numbers`，副球位从 `Special` 按各球位 `Count` 累加偏移取完整号段（双色球蓝球 1 个、大乐透后区 2 个、七乐彩特别号 1 个），位选型按各位下标取。`position=0` 的冷热基准用 `mainDrawCount(balls)`，副球位用 `spec.Count`（如大乐透后区 2/12），全链路口径一致。

基础指标：出现频率、当前/最大/平均遗漏、冷热分档（相对理论频率 >1.2 热 / <0.8 冷）、位置频率、和值/跨度/奇偶/大小/连号/重号。

### 6.2 科学概率与统计区间

| 能力 | 方法 |
|---|---|
| 随机性检验 | χ² 拟合优度（不完全 Gamma 精确 p 值，df=k-1）、单号 Z 分数、滚动窗口出现率、和值/跨度理论对照 |
| 随机性体检（`audit.go`） | 六项可证伪检验：均匀性、形态（精确和值/跨度理论）、序列独立性（lag1–5 Bonferroni×15）、联合依赖（共现置换 / 位间 χ²）、W=200 同口径变点扫描、70/30 样本外预测力；六项 p 值再做 BH-FDR 校正，输出最小可检出偏差 |
| 真实状态走线（`state.go`） | 统计过程控制图语义：中心线 = 精确理论 μ，±1σ/±2σ 噪声带，逐期真实值 Z、10 期滚动均值、窗口均值 Z；不做 K 线/均线形态预测 |
| 回测 / 蒙特卡洛 | 前后段训练验证（hot/cold/balance/random）、xorshift64* 固定种子均匀随机基线 |
| 走势时间聚合 | `scope=year|month|recent30|recent100|day`：当年按月 / 当月每 5 期 / 近 30 期每 5 期 / 近 100 期每 10 期 / 当日形态卡；锚定该彩种最新开奖日 |

**统一统计区间** `window=effective|year|recent200|recent500|all`（默认 `effective`），由 `StatsService.load` 过滤并纳入缓存键；显式 `from/to` 时优先自定义区间。`GET /api/v1/stats/scope` 返回当前口径的期数、起止日期、最新期号与有效起点。

### 6.3 前向留样核验与精确理论基线（`verify.go`、`compound_verify.go`、`inference.go`、`exact.go`、`evaluate.go`）

- **无未来信息**：从 `start_date`（可选）起连续 `rounds` 期（默认 30，上限 200），第 i 轮信息集严格截断为 `draws[:i]`；组号由 `GeneratePicksForCutoff(code, balls, 上一期期号, cfg)` 确定性生成（留样核验与前瞻台账共用此唯一实现），种子由 `lotteryCode|strategy|上一期期号` FNV-1a 派生，结果可复现。
- **奖级按日期版本化**：`lottery.JudgeOn(code, drawDate, m, e)` / `PayoutOn` 按开奖日期选择奖级版本（大乐透 `2019-02-20` 起 9 级、`2026-01-31` 起 7 级；13 个中奖条件不变，4 项固定奖金变动），单式、随机基线、复式核验逐期按当期规则结算；跨版本区间在 `prize_versions` 标明各版本期数，早于 `2019-02-20` 的大乐透回退 9 级并标 `prize_approx`。其余彩种 `version=current`。
- **对照**：同轮生成 `pick_count` 注纯随机基线，配对逐轮差值 z 检验；同期枚举小/大复式逐注核验。
- **稳健统计推断（`inference.go`）**：不依赖正态近似，输出期级中奖率 Wilson 95% 区间（随机基线同口径）、期级配对 McNemar 精确双侧 p 值、注级逐期命中差的移动区块 Bootstrap 95% 区间（区块长 `round(sqrt(n))`，2000 次确定性重采样）。`round_win_significant` 与 `hit_diff_significant` 分离判定：前者显著而后者不显著，说明收益来自**注间分散降低重叠**（组合几何），而非号码命中率更高。
- **结构感知精确理论基线（`exact.go`）**：对每期已生成的号码，枚举副球位全部等概率开奖结果（`ssq` 16、`dlt` 66、`qlc` 30），由当期生效奖级表反推每注的主球最低中奖命中数 `t_i`；再将主球号池按「属于哪些注的号码集」拆成 `2^n` 个 membership 单元做截断组合 DP，精确求得「至少 1 注中奖」概率，**零蒙特卡洛误差**（位置型彩种直接按不同直选注数 / 1000 计算；七乐彩特别号与主号同池不放回，主池排除特别号后同法处理）。注数过多致 DP 状态空间 >250000 时，退化为固定种子 12000 次主球抽样并标记 `exact_approximate=true`。
- **完整零假设检验**：逐期精确概率构成泊松二项分布（各轮 p 可不同），以精确双侧 p 值 `exact_theory_p` 检验实测中奖期数是否偏离完整理论零假设；同时输出 `independent_round_win_prob = 1-(1-p_any)^n` 独立注对照与 `structure_gain = exact - independent`，将副球位去重/分散覆盖带来的负相关增益精确量化。这取代了「单次随机抽样」基线的抽样噪声。
- **输出**：注级中奖率、期级中奖率（至少 1 注中奖）、头奖期数、平均命中、稳健推断、精确理论期望与泊松二项 p 值、三方案成本回报对照、逐期明细。

### 6.4 成本、精确概率与回报率（`compound.go`、`payout.go`）

- **头奖概率** = `combos / ∏ C(N_i, k_i)`（严格精确）；**任意奖级概率**用超几何条件化 + 组合笛卡尔积按官方奖级判定。
- **ROI = 期望奖金 ÷ 成本**；固定奖回报率无假设、精确；含浮动参考回报率使用显式标注的参考单注奖金（双色球 500 万/15 万，大乐透中性情景 700 万/10 万，七乐彩 100 万/5000/1000）。

| 彩种 | 小复式（注/¥） | 头奖 | 任意奖理论 | 大复式（注/¥） | 头奖 | 任意奖理论 | 固定奖 / 参考 ROI |
|---|---|---|---|---|---|---|---|
| 双色球 | 7红+2蓝 = 14 / ¥28 | 1/1,265,792 | 13.44% | 8红+3蓝 = 84 / ¥168 | 1/210,965 | 20.40% | 24.32% / 44.77% |
| 大乐透 | 6前+3后 = 18 / ¥36 | 1/1,190,317 | 13.97% | 7前+4后 = 126 / ¥252 | 1/170,045 | 23.35% | 27.75% / 48.75% |
| 七乐彩 | 8+2 = 16 / ¥32 | 1/3,817,125 | 5.96% | 9+3 = 108 / ¥216 | 1/565,500 | 9.62% | 15.04% / 44.08% |
| 3D / 排列3 | 每位2码 = 8 / ¥16 | 1/125 | 0.80% | 每位3码 = 27 / ¥54 | 1/37 | 2.70% | 52.00% / 52.00% |

**核心结论**：
1. 注级中奖率由边际均匀分布与期望线性性固定，任何选号法不可提升。
2. 复式相对 1 注确定提高期级中奖率；相对「5 注分散单式 + 副球位去重」，大复式在任意奖级上并不更高效，它买的是头奖覆盖倍数（如双色球 84 注 vs 5 注）。
3. 分散单式、小复式、大复式的**每元期望奖金与理论 ROI 完全相同**；复式只等比放大成本、期望奖金与方差。

### 6.5 旋转矩阵缩水覆盖对照实验（`cover.go`、`cover_lab.go`）

- **构造**：在 `m` 码候选池上枚举全部 `C(m,k)` 候选票与 `C(m,t)` 目标 `t`-子集，贪心集合覆盖构造「开奖 `k` 个主号全落候选池时至少中 `t` 个」的缩水票；同时给出全覆盖理论下界 `ceil(C(m,t)/C(k,t))`、实际覆盖率与精确前提概率 `C(m,k)/C(N,k)`。仅适用选号型彩种。
- **严格三方案分解**：每期仅用 `draws[:i]` 生成候选池（`balanced` 三区间保底 / `hot` 历史频率 / `random` 均匀），三方案共用同一确定性副球位序列以隔离主球位效应：
  1. `shrink`：缩水覆盖票；
  2. `pool_random`：同候选池内均匀随机注 → 与 1 的差为**纯覆盖结构效应**；
  3. `full_random`：全号段均匀随机注 → 与 2 的差为**纯候选池效应**。
- **统计判据**：复用 Wilson 区间、McNemar 精确检验、配对区块 Bootstrap；v0.31 起对三方案各自的票组结构计算逐期精确理论概率与泊松二项 p 值，按开奖日期版本结算奖金与 ROI；输出保底前提的实测/理论期数、三方案对照与结论文本。
- **实证结论（截至 v0.31）**：覆盖结构效应在各彩种/预算下均无增益；以双色球 `m=10, 中6保5`、200 期为例，预算 14 注时三方案实测与精确理论一致（p≈0.24）；预算 ≥42 注时副球位 16 码全覆盖，三方案精确理论期级中奖率均为 100%（实测 100%，p=1.0000），但预算 80 注全覆盖时缩水票因票间高相关导致注级中奖率 `4.55%`、ROI `14.8%`，低于同预算全池随机 `6.59%` / `21.6%`。前提 `C(10,6)/C(33,6)=0.000038`（200 期期望 0.038 次），现实中几乎触发不了。缩水覆盖的价值仅是满足条件前提时兑现确定性保底，不改变单注概率与每元期望回报。

### 6.6 前瞻留样审计台账（`model/ledger.go`、`repository/ledger.go`、`service/ledger.go`、`evaluate.go`）

- **动机**：`/stats/verify` 是按日期回溯复算，可反复重跑并存在事后选择风险；台账把组号在**开奖前冻结落库**，积累真正前瞻、不可覆写的独立样本（借鉴社区预测审计台账做法）。
- **冻结**：以当前库中最新已开奖期号 `cutoff_issue` 为数据截止点，调用 `GeneratePicksForCutoff` 生成方案（与留样核验同源），落库策略配置 JSON、FNV-1a 参数指纹 `config_hash`、确定性种子依据、精确理论中奖概率与创建时间。唯一索引 `(lottery_code, cutoff_issue)` 保证幂等且禁止事后修改。
- **结算**：找到 `cutoff_issue` 之后的首条新开奖，调用 `stats.EvaluatePicks` 按当期生效奖级版本逐注结算，写入中奖注数、最好奖级、奖金、浮动部分、实际开奖号与结算时间；过程完全复用官方奖级与精确理论计算，不另立口径。
- **自动推进**：`Scheduler` 每轮抓取结束后执行 `SettleAndFreeze`（先结算、再冻结当前 cutoff 的下一期）；前端亦可手动触发 `freeze` / `settle`，并传入当前策略配置。
- **汇总**：按冻结样本的逐期精确理论概率给出期级中奖率、Wilson 95% 区间、精确期望中奖期数与泊松二项双侧 p 值，以及投入/奖金/ROI 与按策略指纹分组的结算期数。

---

### 6.7 社区策略对撞机（`community.go`）

从 GitHub 与彩民社区（Hot/Cold、遗漏回补、χ² 偏离、重号/邻号/斜连、和值均线通道、尾数、一阶马尔可夫、多策略投票、前视偏差）提炼 12 类信号，统一到严格前向留样 + 精确理论基线竞技：

- 所有信号策略共用同一副球位去重序列与分散覆盖逻辑（另设「纯均匀随机」关闭去重以量化组合几何），仅主球位权重不同，把「选号信号」与「组合几何」分离。
- 逐期 `draws[:i]` 截断，用 `ExactTheoryOf` 求实际票组精确零假设，泊松二项精确双侧检验 + BH-FDR 校正；与理论均衡策略配对 McNemar 精确检验亦做 BH 校正。
- 附带「前视偏差演示」：偷看当期开奖可把期级中奖率人为抬到 100%，说明事后回测为何容易自我欺骗。
- 实测（5 彩种 40–60 期）：BH-FDR 5% 下 **0/12 显著**；副球位去重结构增益 `ssq +4.38pp / dlt +2.46pp / qlc +0.55pp / 位选型 0`，所有策略常态 ROI 恒负。

### 6.8 胆拖结构精确实验室（`dantuo.go`）

源自社区「胆拖结构理论」的方法论，用两套独立算法交叉验证：

- **快速精确分类**（`dantuoExactWinProb`）：把开奖分为「胆 / 拖 / 池外」四类，超几何枚举 `(d_f,p_f,d_b,p_b)`，由可达命中区间判定是否存在中奖注；复杂度与注数无关，零抽样误差。
- **展开票组 DP**（`expandDantuo` + `ExactTheoryOf`）：用于号码对称性恒等验证与七乐彩同池不放回情形；交叉测试证明两法在精确口径下逐位一致。
- 输出预算内全部合法胆拖结构、四目标最优（最高中奖率 / 中奖率+头奖 / 头奖概率 / 每元中奖率）、后区设胆代价矩阵、换胆码恒等验证与凯利 f*。
- 实测（2026-12-24）：`ssq` 预算 ¥1680 枚举 413 种结构，最高 36.64%（前 2 胆+9 拖 / 后 0 胆+5 拖，630 注）；后区设 1 胆代价 **−20.00pp**（`dlt` 后 2 胆代价亦显著）；所有结构参考 ROI 44.77% / 固定奖 ROI 24.32% 恒定，凯利 `f*=0`，恒等验证通过。

### 6.9 倍投资金审计与分奖稀释（`betting.go`）

- **马丁格尔逐阶表**：每阶按确定性去重票组算精确期级中奖率、到达概率、累计投入与连败触顶概率；真实历史走期资金曲线 + 确定性 200 路径条件均值仿真分位。
- **期望守恒**：每阶期望奖金线性放大，单轮精确期望净额恒为负，凯利 `f*=0`；`ssq` 1 注 ×2 倍 ×6 步单轮最大投入 ¥126、期望净额 ¥−17.03，16 注覆盖全 16 蓝使「至少中一次任意奖」达 100%，但多为末等奖，仍净亏。
- **生日号分奖稀释**：主球全 ≤31 组合占比 `C(31,6)/C(33,6)=66.5%` 对比历史实测，给出简化碰撞倍数 ×1.50；规避生日号不改中奖概率，只可能降低中大奖后的分奖人数。

## 7. API 设计（REST，按主题分组）

统一响应：`{ "code": 0, "message": "ok", "data": { ... } }`，全部位于 `/api/v1`。

**主题① 数据获取**

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/lotteries` | 彩种列表（含球位规格、有效起点） |
| `GET` | `/draws` | 开奖数据查询（分页/日期/彩种） |
| `GET` | `/draws/recent` | 最近开奖（默认 5 期） |
| `GET` | `/draws/export` | 导出开奖数据（`format=csv|xlsx`） |
| `GET` | `/draws/check` | 数据完整性检查（重复期号/期号断档/号码越界与重复/日期单调性，按固定球位规格校验） |
| `POST` | `/draws/import` | 导入 CSV/Excel（multipart） |
| `POST` | `/draws/fetch` | 从官方源抓取最近开奖 |
| `GET` | `/draws/sources` | 可抓取数据源列表 |
| `GET` | `/draws/fetch/logs` | 抓取日志 |
| `GET` | `/draws/auto/status` | 自动更新内存态 |
| `POST` | `/draws/auto/update` | 手动触发全量增量更新（异步） |
| `POST` | `/draws/auto/backfill` | 历史回补（同步） |
| `DELETE` | `/draws/batch` | 批量删除（按条件） |
| `DELETE` | `/draws/:id` | 删除单条 |

**主题② 数据分析 + 策略**

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/strategy/config` | 策略默认配置、当前生效配置、预设、字段元信息 |
| `PUT` | `/strategy/config` | 持久化活动策略配置（支持部分字段），实时生效于自动冻结 |
| `GET` | `/stats/scope` | 当前统计区间口径（期数/起止/最新期号/有效起点） |
| `GET` | `/stats/frequency` | 频率统计 |
| `GET` | `/stats/omission` | 遗漏统计 |
| `GET` | `/stats/heat` | 冷热分布 |
| `GET` | `/stats/trend` | 走势数据（按位置） |
| `GET` | `/stats/trend/time` | 时间范围走势（`scope=year|month|recent30|recent100|day`） |
| `GET` | `/stats/shape` | 形态统计 |
| `GET` | `/stats/combo` | 组合分析（连号/重号/跨度） |
| `GET` | `/stats/chisq` | 卡方拟合优度检验 |
| `GET` | `/stats/deviation` | 号码偏离度 |
| `GET` | `/stats/rolling` | 滚动窗口出现率 |
| `GET` | `/stats/sumdist` | 和值/跨度分布 |
| `GET` | `/stats/state` | 真实逐期状态走线（`limit=30|60|100|200`） |
| `GET` | `/stats/audit` | 随机性与漂移体检（六项检验 + BH + 功效） |
| `GET` | `/stats/backtest` | 选号策略历史回测 |
| `GET` | `/stats/verify` | 前向留样核验（`rounds` / `start_date` / `config`）+ 稳健统计推断 |
| `GET` | `/stats/cover-lab` | 旋转矩阵缩水覆盖对照实验（`rounds` / `start_date` / `pool_size` / `ticket_budget` / `keep_main` / `pool_mode`） |
| `GET` | `/stats/cover-exact` | 缩水票组的精确奖级分布与 ROI（枚举全部 C(m,k) 开奖子集，条件期级中奖率 / 逐级奖级概率 / 固定与参考 ROI / 与全池 ROI 恒等验证） |
| `GET` | `/stats/compound-exact` | 复式精确解码（`pool_sizes=8,3`，枚举各球位号池内开出数的超几何分布与命中区间，输出展开注数/成本、逐级至少 1 注中奖概率、期望奖金、ROI、同注数同池拆单对照） |
| `GET` | `/stats/chase-lab` | 追号回本审计（`tickets_per_step` / `multiplier` / `steps`，逐阶累计投入、到达概率、回本所需奖级、回收概率、触顶概率、凯利） |
| `GET` | `/stats/param-lab` | 策略参数精确理论敏感性扫参（`samples` 个真实截止期，输出精确期级概率、结构增益、每元覆盖、参数极差与结构杠杆结论） |
| `GET` | `/stats/community-lab` | 社区策略对撞实验（`rounds` / `pick_count` / `from`，12 类信号 + 精确理论 + BH-FDR + 前视偏差演示） |
| `GET` | `/stats/dantuo-lab` | 胆拖结构精确优化器（`budget` / `max_tickets` / `front_pool` / `back_pool`，四目标最优 + 后区设胆代价 + 换胆恒等验证） |
| `GET` | `/stats/betting-lab` | 倍投/追号资金审计与生日号分奖稀释（`base_tickets` / `multiplier` / `max_steps` / `rounds`） |
| `GET` | `/stats/simulate` | 蒙特卡洛模拟 |
| `GET` | `/stats/compound-odds` | 小/大复式精确概率与成本 |
| `GET` | `/stats/payout` | 官方奖级奖金表、固定/参考 ROI |
| `GET` | `/stats/export` | 统计结果导出（`format=csv|xlsx`） |
| `GET` | `/stats/cache` | 缓存命中率监控 |

**前瞻台账**

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/ledger/summary` | 前瞻样本汇总（`lottery_code` 可选）+ 精确理论泊松二项检验 |
| `GET` | `/ledger/entries` | 逐期冻结与结算明细（`lottery_code` / `limit`），含冻结组号 |
| `POST` | `/ledger/freeze` | 开奖前冻结下一期（`lottery_code` 可选，body 可带 `config`；按 cutoff 幂等） |
| `POST` | `/ledger/settle` | 结算已开奖的冻结记录（`lottery_code` 可选） |

`StatsRequest` 公共字段：`lottery_code` / `from` / `to` / `position`（-1 整体，0..n 球位）/ `window` / `scope` / `limit`。

---

## 8. 前端页面与交互

### 8.1 路由（16 页）

```
/  → /dashboard
├── /dashboard            总览：数据状态条 + 最近开奖 5 期 + 四卡指标 + 理论组号推荐 +
│                         小/大复式与官方奖级表 + 「策略参数设置」面板
├── /data                 数据管理：自动更新状态/抓取日志、导入/导出/删除/完整性检查
├── /stats/frequency      频率统计
├── /stats/omission       遗漏分析
├── /stats/heat           冷热分布
├── /stats/trend          走势图（当年按月 / 当月每5期 / 近30·100期 / 当日形态卡）
├── /stats/state          状态走线（真实值 + 理论 ±1σ/±2σ + 滚动均值）
├── /stats/shape          形态统计
├── /stats/combo          组合分析
├── /stats/audit          随机性体检（六项检验 + BH + 功效）
├── /stats/probability    科学概率（卡方/偏离度/滚动率/和值分布）
├── /stats/backtest       历史回测
├── /stats/verify         留样核验（KPI + 稳健推断 + 精确理论基线 + 三方案同期对照 + 缩水覆盖实验台 + 逐期明细）
├── /stats/community      社区策略实验室（12 类信号对撞榜 + 胆拖结构精确优化器 + 倍投与分奖稀释审计）
├── /stats/simulate       蒙特卡洛模拟
└── /ledger               前瞻台账（开奖前冻结 + 策略指纹 + 结算明细 + 精确理论对照）
```

### 8.2 设计系统

**工业仪表盘（Industrial / utilitarian）**：展示字 Barlow Condensed 700，数值/标签 IBM Plex Mono 400/500/600（本地 `web/public/fonts/` 内嵌，离线可用），中文配思源/雅黑；琥珀为唯一强调色，明暗双主题走 `html.dark` 语义令牌；等宽数字、发丝边框、工程网格背景、鼠须焦点环、`prefers-reduced-motion` 降级；`<900px` 折叠侧栏、`<768px`/`<600px` 逐级堆叠。

| 文件 | 职责 |
|---|---|
| `styles/tokens.css` | 语义色板、字阶、间距、阴影、Element Plus `--el-*` 覆盖 |
| `components/BallNumber.vue` | 球号视觉（red/blue/amber/green/neutral × solid/soft × sm/md/lg） |
| `components/PageHeader.vue` | 标题/副标题/彩种徽标/操作插槽 |
| `components/Icon.vue` | SVG 线性图标库 |
| `components/ChartGuide.vue` | 可折叠「怎么读这张图」术语与颜色说明，覆盖 10 个图表页 + Audit |
| `components/DataScopeBar.vue` | 口径/样本期数/起止日期/最新期号/球位切换器/免责声明 |
| `utils/chartPalette.ts` | 图表色板唯一来源，禁止页面内联色值 |

### 8.3 关键交互

- **彩种上下文全局化**：顶栏切换器是唯一切换入口，`lotteryStore.currentCode` 持久化 localStorage，全站联动刷新；数据管理页可独立选择彩种。
- **统计区间与球位**：顶栏 `window` 选择器通过 axios 请求拦截器注入；`DataScopeBar` 提供球位分段切换（`?pos=N` 直达），形态/组合/体检/回测/模拟固定主球位并显式标注。
- **推荐与策略调参**：`Dashboard.vue` 展示按 `pick_count` 生成的单式、定位胆与小/大两档复式（含注数、金额、期级中奖率、头奖概率、成本与期望奖金、理论 ROI）；「策略参数设置」面板可切换预设或逐项调参，实时影响推荐与留样核验，不动其他模块。
- **留样核验**：可按起始日期与轮数复算，展示投入/奖金/ROI KPI、Wilson/McNemar/Bootstrap 稳健推断、结构感知精确理论基线与泊松二项 p 值、单式/小复式/大复式同期对照，以及可调参数的「旋转矩阵缩水覆盖实验台」（选号型彩种可见，含三方案精确理论对照）。
- **前瞻台账**：按彩种筛选汇总与明细，点击「冻结下一期」以当前策略配置冻结 5 彩种方案（幂等），开奖后自动或手动结算；展示策略指纹分布、精确理论期望与实测对照，展开行可查看不可修改的冻结组号。

---

## 9. 目录结构

```
caipiao/
├── README.md                # 项目速览与快速开始
├── ARCHITECTURE.md          # 本文档
├── embed.go                 # go:embed all:web/dist
├── main.go                  # 入口：初始化 DB/调度/路由
├── go.mod / go.sum
├── internal/
│   ├── config/              # viper 配置
│   ├── lottery/             # ★ 固定业务单一事实来源（specs/prizes/odds）
│   ├── strategy/            # ★ 可变策略单一事实来源（16 参数/5 预设）
│   ├── model/               # Draw / LotteryConfig / FetchLog / LedgerEntry
│   ├── repository/          # SQLite CRUD（含 LedgerRepo）
│   ├── cache/               # 统计结果内存缓存
│   ├── fetcher/             # 福彩/体彩数据源适配器
│   ├── importer/            # CSV/Excel 解析
│   ├── stats/               # ★ 纯函数统计引擎（audit/state/verify/exact/evaluate/inference/cover/cover_lab/compound/payout/param_lab/community/dantuo/betting）
│   ├── service/             # 业务编排 + 自动更新调度 + 前瞻台账
│   ├── handler/             # HTTP 层（draw/stats/strategy/ledger）
│   └── router/              # 路由注册
├── web/
│   ├── src/
│   │   ├── domain/          # lottery.ts / strategy.ts（前端领域同源）
│   │   ├── api/             # Axios 封装与缓存
│   │   ├── components/      # BallNumber / PageHeader / Icon / ChartGuide / DataScopeBar
│   │   ├── composables/     # useChartTheme
│   │   ├── stores/          # lottery / statsCache / statsWindow / strategy
│   │   ├── styles/          # tokens.css
│   │   ├── utils/           # recommend.ts / chartPalette.ts
│   │   ├── views/           # 16 个页面
│   │   └── router/
│   ├── public/fonts/        # 本地字库
│   └── dist/                # 构建产物（go:embed 内嵌）
├── scripts/                 # factor_audit.py / strategy_lab.py（可复现实验）
├── testdata/                # 测试用开奖 CSV 样本
└── data/                    # SQLite 数据目录（运行时生成，不入库）
```

---

## 10. 已确认决策与约束

| 项 | 结论 |
|---|---|
| 彩种范围 | 仅国内热门 5 彩种 `ssq/dlt/fc3d/pl3/qlc`，彼此独立，无跨彩种分析 |
| 数据来源 | 官方公开源自动抓取 + 手动 CSV/Excel 导入；本地 SQLite 持久化 |
| 部署形态 | Go 单文件内嵌前端，无用户体系 |
| 显示范围 | `window=effective` 默认；时间走势按当年/当月/当日收敛；最近开奖仅 5 期 |
| 统计口径 | 全局统计区间 + 大乐透有效起点 2014-01-01；副球位全维度可切换 |
| 策略边界 | 固定业务改 `internal/lottery`，可变策略改 `internal/strategy` + 前端面板，两者互不影响 |
| 概率立场 | 只做统计描述与精确概率/成本计算，不预测、不承诺命中率 |
| 前瞻留痕 | 台账冻结后不可覆写，按 `(lottery_code, cutoff_issue)` 幂等；策略调参只影响下一次冻结 |

---

## 11. 验证与迭代沿革

### 11.1 现行验证

- **自动测试**：`CGO_ENABLED=1 go test -race ./...` 全绿，覆盖统计引擎、随机性体检、前向留样、复式与 ROI 精确值、策略隔离与配置钳制、并发调度。
- **静态与构建**：`go vet`、`npx tsc --noEmit`、`npx vite build`、`go build` 全绿。
- **数据复算**：后端统计/核验结果与独立 SQLite 复算逐项 0 不符；重构前后 96 项 API 快照比对，91 项确定性接口逐字节一致，5 项 `/stats/simulate` 仅蒙特卡洛数值差异。
- **策略隔离实测**：`ssq` 10 期留样，默认 → 自定义（8 注 / omit / σ=0.4 / 关闭副球位去重）：组号、投入与中奖注数变化；`prize_rule`、复式注数与 `fixed_roi` 完全一致。
- **奖级版本化实测**：`dlt` `2025-06-01` 起 120 期留样，`prize_versions={"dlt-2019-9":112,"dlt-2026-7":8}`，`prize_approx=false`，跨 `2026-01-31` 逐期正确切换，奖级分布含旧规「八/九等奖」。
- **社区方法论实证（v0.30）**：
  - 稳健检验（最近 100 期）：`ssq` 期级 `43.0%` vs 随机 `23.0%`，McNemar `p=0.0045`（显著）而命中差 Bootstrap `[-0.71, 0.13]` 含 0 → 优势来自注间分散而非命中率；`dlt / fc3d / pl3 / qlc` 均未检出显著差异；`ssq` `2025-06` 起 50 期 `p=1.0000`（纯噪声）。（该 100 期显著结果在 v0.31 精确理论 + BH-FDR 多窗口复核下归为小样本波动，见下条。）
  - 缩水覆盖（200 期，`ssq m=10 中6保5`）：预算 14/42/80 注的「缩水 vs 同池随机」McNemar `p=1.0000`，覆盖结构无实证增益；预算 80 注全覆盖时缩水注级中奖率 `4.55%`、ROI `14.8%`，低于同预算全池随机 `6.59%` / `21.6%`；`dlt / qlc` 因候选池过小出现显著负向候选池效应（`p=0.0000`）。
- **精确理论基线实证（v0.31）**：
  - 算法正确性：单注精确概率与官方奖级表 `singleRankProbs` 五项彩种逐一吻合（误差 <1e-5）；五注票组结构与 200000 次均匀蒙特卡洛在 5 彩种上误差均在 4σ 内（如 `ssq` exact 0.26831 vs MC 0.26829）。
  - 多窗口 × 多重检验（5 彩种 × 50/100/200 期 = 15 项精确理论泊松二项检验）：`ssq` 50 期 `48.0%`、100 期 `43.0%` 理论 `32.9%`（p=0.0382 / 0.0450），200 期回落至 `36.0%`（p=0.3955）；BH-FDR 5% 下 **0/15 显著**，说明此前 100 期「显著优势」属小样本波动，全部彩种实测与精确理论一致。
  - 覆盖实验精确化：预算 42/80 注覆盖全部 16 个蓝球时三方案精确理论均为 100%（实测 100%，p=1.0000），修正了此前大注数回退独立近似造成的假显著（p=0.0000）；预算 14 注走固定种子 12000 次抽样近似并显式标记 `exact_approximate=true`，三方案实测与理论 p≈0.24。
- **前瞻台账实测**：冻结 5 彩种当前 cutoff（指纹 `81230ef9`，每期 5 注），重复冻结幂等返回同一批记录，目标期未开奖时结算 0 期；单测覆盖冻结—同源性—幂等—结算—汇总—参数变更隔离全链路。
- **参数敏感性精确扫参（v0.32）**：在最近 8 期真实截止期上以生产同源组号算法 × `ExactTheoryOf` 扫 9 类参数共 41 组配置。`ssq` 仅「副球位去重」有可证结构效应（期级 29.89% → 32.93%，+3.05pp；纯随机基线 27.60%，低 5.34pp），其余 15 项形态/加权参数极差均 < 0.02pp（只改变随机路径）；`pick_count` 提升覆盖但每元覆盖效率随注数递减，理论 ROI 恒定 44.77%（固定奖 24.32%）。`dlt / qlc / fc3d / pl3` 结论一致，位选型两彩种无任何结构杠杆。
- **数据完整性审计与污染清理（v0.32）**：`/draws/check` 扩展号码合法性（越界/组内重复/数量不符/同池主副球重叠）与日期单调性校验；据此发现 `testdata/*_sample.csv` 的 20 条示例记录（7 位 `2026001..2026010`，等差数列特征）曾于初始化时混入 `dlt/pl3` 生产库，与官方 5 位期号同期重复且号码冲突。备份 `data/caipiao.db.bak-synthetic-cleanup` 后按 ID 精确删除这 20 条，5 彩种复核全部 `ok=true`（`ssq 1000 / dlt 2965 / fc3d 1000 / pl3 5000 / qlc 1000`，0 重复、0 断档、0 号码异常、0 日期异常）。
- **社区策略对撞实测（v0.33）**：调研 GitHub 社区 `tintosm911/DLT-SSQ`、`UlionTse/lotterycn`、`ZDMmin/lottery-select-lab`、`wuyunjiegithub/lottery-playground`、`IOI-LottoLab` 与 Lotterycodex 等方法论，提炼 12 类常见信号统一到严格前向留样。5 彩种 40–60 期检验，BH-FDR 5% 下 **0/46 项显著**；副球位去重增益 `ssq +4.38pp / dlt +2.46pp / qlc +0.55pp / 位选型 0`；前视偏差演示可将诚实口径 43.3% 人为抬至 100%。
- **胆拖精确分类算法交叉验证（v0.33）**：`dantuoExactWinProb` 与展开票组 `ExactTheoryOf` 在 `ssq/dlt` 多组结构上逐位一致（精确口径误差 <1e-5，DP 退化 MC 时误差在抽样噪声内）。`ssq` 预算 ¥1680 枚举 413 种结构，最高 36.64%（前 2 胆+9 拖 / 后 0 胆+5 拖，630 注），后区设 1 胆代价 −20.00pp；`dlt` 491 种结构最高 47.43%，参考 ROI 48.75% / 固定 27.75%；所有结构 ROI 恒定、凯利 `f*=0`、换胆码恒等验证通过。
- **倍投与分奖稀释实测（v0.33）**：`ssq` 1 注 ×2 倍 ×6 步单轮最大投入 ¥126、连败触顶 0%（16 注覆盖全 16 蓝）、每轮精确期望净额 ¥−17.03（仅固定奖 ¥−23.34）；生日号全 ≤31 组合占比 66.5%，简化碰撞倍数 ×1.50。
- **复式精确解码（v0.35）**：`CompoundExactDecode` 枚举各球位「号池内开出数」的超几何分布与可达命中区间，精确求复式展开票组的逐级「至少 1 注中奖」概率与期望奖金。`ssq` 8+3 复式（84 注，¥168）：期级任意奖 20.40%、头奖 4.74e-6、期望奖金 ¥75.22、参考 ROI 44.77%（固定 24.32%）；同注数同池拆成独立单式对照期级 99.71%，但期望奖金与 ROI 完全相同（期望线性性）。`dlt` 6+3 → 18 注、参考 ROI 48.75%；`fc3d` 位选型同样支持。
- **缩水覆盖精确奖级分布与 ROI（v0.34）**：`CoverExact` 枚举候选池全部 C(m,k) 开奖子集，按官方日期版本化奖级表（`lottery.LevelsOn`）聚合票组逐级中奖概率与精确期望奖金。`ssq` 10 码池 42 注（中 6 保 5，覆盖 87.3%）：前提成立条件期级中奖率 100%、条件参考 ROI 1105.1%（仅固定奖 26.2%）、前提概率 0.019%；整体 ROI 由期望线性性精确等于官方参考 44.77%（偏差 −0.001pp）。七乐彩 `qlc` 与「位选型拒绝」均按同源口径。**关键结论**：条件 ROI 不是可赚的钱——它只描述「前提已发生时」的奖金密度，前提概率极低；整体 ROI 恒等于单注参考回报率，与票组结构无关。
- **追号回本审计（v0.34）**：`ChaseLab` 逐阶累计投入、到达概率、回本所需最差奖级（按奖金金额序而非 rank 序，修正了 `amount[r] >= cum` 判定的排序 Bug）、回收概率与触顶概率。`ssq` 1 注×2 倍×6 级：总投入 ¥126、触顶概率 1.26%、第 6 级回本需四等奖（¥200）、回收概率 0.0444%、每轮期望净额 ¥−22.53、凯利 f*=0。追号不改变负期望，只把风险从「小奖少」换成「断崖面大」。

### 11.2 迭代沿革（已沉淀成果）

| 版本 | 沉淀内容 |
|---|---|
| v0.8–v0.10 | 工业仪表盘设计系统、彩种解耦、顶栏全局上下文 |
| v0.11–v0.16 | 理论推导重构：精确和值/跨度/超几何典型域、完整球位与副球位覆盖、统计口径修复 |
| v0.17 | 多因素实证扫描、`window` 区间体系、六项体检 + BH + 功效；确立「无稳定可外推选号规律」 |
| v0.18–v0.20 | 真实数据状态走线、图表说明组件、UI 精致化、`/stats/scope` 口径条 |
| v0.21–v0.22 | 副球位全维度统计与冷热基准修正（蓝球/后区/特别号全链路） |
| v0.23–v0.25 | 前向留样核验、指定起始日期、副球位去重覆盖设计；大样本实验确认「注级不可提升、期级靠负相关覆盖」 |
| v0.26–v0.27 | 小/大复式精确概率、成本与 ROI、现行官方奖级校正（大乐透 7 级、七乐彩 7 奖等） |
| v0.28 | 固定业务收拢至 `internal/lottery` + `web/src/domain/lottery`，单一事实来源 |
| v0.29 | 可变策略收拢至 `internal/strategy` + `web/src/domain/strategy`，16 项参数 + 5 预设 + 前端调参面板，策略与固定业务彻底隔离 |
| v0.30 | 大乐透奖级按开奖日期版本化（2019 九级 / 2026 七级）；留样新增 Wilson / McNemar / 区块 Bootstrap 稳健推断；旋转矩阵缩水覆盖三方案同预算对照实验与 `/stats/cover-lab` |
| v0.31 | 结构感知精确理论基线（副球位枚举 + membership 单元分解 DP + 泊松二项精确检验）；确定性组号生成统一为 `GeneratePicksForCutoff`；前瞻留样审计台账（冻结/指纹/结算/自动推进 + `/ledger/*` + `/ledger` 页面） |
| v0.32 | 策略配置后端持久化（`strategy.Store` + `GET/PUT /strategy/config`，自动冻结实时读取前端调参）；`/stats/param-lab` 精确理论参数敏感性实验室（证实仅副球位去重具备可证结构杠杆）；`/draws/check` 号码/日期完整性校验并清除 20 条示例数据污染 |
| v0.33 | 社区策略方法论调研与对撞机（12 类信号 + 精确理论 + BH-FDR + 前视偏差演示，`/stats/community-lab`）；胆拖结构精确分类算法与预算优化器（`/stats/dantuo-lab`）；倍投资金曲线与生日号分奖稀释审计（`/stats/betting-lab`）；新增第 16 页「社区策略实验室」 |
| v0.34 | 缩水覆盖精确奖级分布与 ROI（`/stats/cover-exact` + `CoverExact`，枚举 C(m,k) 开奖子集 + 精确扣款和奖级聚合）；追号回本审计（`/stats/chase-lab` + `ChaseLab`，按奖金金额序判定回本等级）；`lottery.LevelsOn` 导出版本化奖级表；Verify 覆盖卡新增精确奖级子卡、Community 页新增追号卡 |
| v0.35 | 复式精确解码（`/stats/compound-exact` + `CompoundExactDecode`，任意选号数 `pool_sizes` 枚举命中区间，输出逐级至少 1 注概率、期望奖金、ROI 与「同注数同池拆单」对照）；Verify 新增复式解码器交互（自动带出当前彩种小复式默认选号数） |

---

## 附：风险提示

- **数据合规**：自动抓取官方接口已设彩种间串行 + 800ms 间隔 + 指数退避，仍需关注来源协议与频率限制。
- **统计误导**：所有输出均为历史统计与精确概率，页面须明示「不含预测、仅供参考」；浮动奖 ROI 依赖显式参考奖金假设，实际由当期奖池与中奖注数决定。
- **SQLite 并发**：单机单进程适用；多进程/多实例场景需迁移数据库并调整抓取单飞锁。
