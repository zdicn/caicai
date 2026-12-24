# caipiao · 国内热门彩票概率统计工具

Go + Vue 3 单文件彩票统计与概率分析工具。覆盖 5 个相互独立的彩种，本地 SQLite 持久化，无用户体系、无登录。

> **科学立场**：彩票各期独立同分布，单注等概率。本工具只做历史统计描述、精确组合概率与覆盖/成本计算，**不预测开奖结果**，任何选号法都不能提升单注中奖概率或每元期望回报。

## 支持彩种

| 彩种 | 代码 | 规格（2 元/注） | 有效统计起点 |
|---|---|---|---|
| 双色球 | `ssq` | 红 6/33 + 蓝 1/16 | — |
| 大乐透 | `dlt` | 前 5/35 + 后 2/12 | 2014-01-01 |
| 福彩3D | `fc3d` | 百/十/个位各 0–9 | — |
| 排列3 | `pl3` | 百/十/个位各 0–9 | — |
| 七乐彩 | `qlc` | 号码 7/30 + 特别号 1/30 | — |

## 快速开始

### 单文件运行（推荐）

`web/dist` 已提交到仓库并由 `embed.go` 内嵌，编译后只需一个可执行文件：

```bash
CGO_ENABLED=1 go build -o caipiao.exe .
./caipiao.exe
# 浏览器打开 http://localhost:8080
```

Windows 下需安装支持 CGO 的 GCC（如 TDM-GCC / MinGW-w64），因为 SQLite 驱动 `mattn/go-sqlite3` 依赖 C 编译。

### 前端开发模式

```bash
cd web
npm install
npx vite --port 5173        # 代理 /api 到 localhost:8080
npx tsc --noEmit            # 类型检查
npx vite build              # 产物输出到 web/dist，供 go:embed 内嵌
```

### 配置

环境变量优先于默认值：

| 变量 | 默认值 | 说明 |
|---|---|---|
| `CAIPIAO_PORT` | `8080` | 监听端口 |
| `CAIPIAO_DATA_DIR` | `<cwd>/data` | SQLite 与活动策略配置目录 |
| `CAIPIAO_AUTO_UPDATE` | `true` | 每日自动抓取开关 |
| `CAIPIAO_AUTO_UPDATE_TIME` | `21:00` | 每日抓取时刻 |

运行时生成 `data/caipiao.db`（开奖/抓取日志/留样台账）与 `data/strategy.json`（当前生效策略），均不入库。

## 界面预览

> 以下为按真实控件与文案绘制的界面结构示意（非实机截图，用于说明布局与可调项）。

**总览（Dashboard）**——最近开奖、热/冷/遗漏/χ² 指标卡、选号推荐与可调策略参数：

![总览界面](docs/screenshots/dashboard.svg)

**留样核验（Verify）**——期数/起始日可调，KPI + 精确理论对比 + 复式/缩水对照：

![留样核验界面](docs/screenshots/verify.svg)

**社区策略实验室（Community）**——信号对撞榜、胆拖结构优化、倍投/追号回本审计：

![社区策略实验室界面](docs/screenshots/community.svg)

**16 个分析页一览**：

| 分组 | 页面 | 主要回答 |
|---|---|---|
| 概览 | 总览 | 最近开奖、冷热遗漏、选号推荐 |
| 号码分析 | 频率 · 遗漏 · 冷热 · 走势 · 状态走线 | 号码历史分布是否偏离理论 |
| 形态与组合 | 形态 · 组合 · 时间聚合 | 和值/跨度/奇偶/跨度是否异常 |
| 概率验证 | 科学概率 · χ² · 随机性体检 · 回测 · 蒙特卡洛 | 数据是否均匀、是否有可外推规律 |
| 组号 | 推荐 · 复式 · 复式解码 · 缩水 · 参数扫参 | 同预算下怎样覆盖最有效 |
| 实验室 | 社区策略 · 胆拖 · 倍投 · 追号回本 | 社区说法与资金管理是否成立 |
| 留痕 | 前瞻台账 | 开奖前冻结组号、开奖后自动结算 |

## 主要功能

**① 数据获取**
- 官方源自动抓取（福彩 `cwl.gov.cn`、体彩 `sporttery.cn`）：启动补抓、每日定时、手动触发、历史回补，单飞锁 + 800ms 间隔 + 指数退避。
- CSV / Excel 手动导入、导出；完整性校验（重复期号、断档、号码越界/重复、日期单调性）。
- 增量持久化到 SQLite，唯一索引 `lottery_code + issue` 去重。

**② 数据分析（16 个页面）**
- 基础：频率、遗漏、冷热、走势、真实数据状态走线、形态、组合、时间聚合（当年/当月/当日）。
- 检验：χ²、Z、滚动频率、lag1–5 自相关、共现置换、变点扫描、六项随机性体检 + BH-FDR、70/30 样本外预测力、蒙特卡洛。
- 组号：理论均衡 5 注单式 + 小/大复式，16 项可调策略参数与 5 组预设（`GET/PUT /api/v1/strategy/config` 持久化，调参不影响固定业务模块）。
- 精确理论：副球位枚举 + membership 单元分解 DP 求「至少一注中奖」精确概率、泊松二项双侧检验、Wilson 95% CI、McNemar 精确检验、区块 Bootstrap、成本与 ROI、大乐透奖级按日期版本化。
- 实验与留痕：前向留样核验、旋转矩阵缩水覆盖三方案对照、参数敏感性实验室（`/stats/param-lab`）、开奖前冻结且不可覆写的前瞻台账（`/ledger`）。
- 社区策略实验室（`/stats/community`）：12 类社区信号对撞（热号/追冷/遗漏回补/χ² 偏离/关系码/和值通道/尾数/马尔可夫/投票集成 + 前视偏差演示）、胆拖结构精确分类与预算优化、倍投/追号资金曲线与生日号分奖稀释审计、追号回本审计（`/stats/chase-lab`）。
- 缩水覆盖精确奖级分布（`/stats/cover-exact`）：枚举候选池全部 C(m,k) 开奖子集，按日期版本化奖级表求票组逐级中奖概率、条件期级中奖率与精确 ROI；整体 ROI 与单注参考回报率恒等（期望线性性）。
- 复式精确解码（`/stats/compound-exact` + Verify 页解码器）：给定任意复式选号数（`pool_sizes`），精确枚举命中区间求逐级「至少 1 注中奖」概率、期望奖金、ROI，并给出「同注数同池拆单」对照。
- 拆单结构优化（`/stats/split-lab` + Verify 页拆单表）：固定选号池与注数预算，精确对照「复式展开 / 贪心拆单 / 同池随机 / 重复同注」四种结构的期级中奖率，回答「同预算怎么拆单式中奖最多」。

**已验证的核心结论**：16 项策略参数与 12 类社区选号信号中，真正有可证结构效应的只有「副球位去重」（负相关提高期级覆盖）；胆拖只改变同预算下的中奖率（双色球后区设胆代价约 −20pp），不改每元期望；倍投放大成本与方差、凯利 `f*=0`；缩水覆盖无额外增益；所有组号方案的每元期望回报恒定。

## 用这个框架验证你自己的策略

本项目不只给结论，更是一套**可供任何人检验自己想法的实验框架**。上面的结论只针对项目内置的策略与信号；你若有一个新想法（选号法、过滤规则、缩水矩阵、倍投/追号变体、形态筛选、社区流传的「规律」），都可以用同一套口径去证伪或验证，**不排除还能发现新的结构效应**——比如某个尚未被检验的覆盖几何、或某个只在特定彩种/特定预算下出现的期级增益。

**为什么能信这套框架**

- **前向留样**：每一个实验都严格只用「当期之前」的历史数据生成号码（`GeneratePicksForCutoff` 是唯一确定性组号实现），杜绝未来信息。
- **两级对照**：同一批真实开奖、同一期数/预算，同时跑「你的策略」与「随机 / 同池随机 / 独立基线」，用配对检验判断差异。
- **精确理论零假设**：`ExactTheoryOf` 用副球位枚举 + membership 单元分解 DP 算出「至少一注中奖」的精确概率（零蒙特卡洛误差），再用泊松二项双侧检验判断实测是否偏离，而不是拿一次随机抽样当基线。
- **稳健推断**：Wilson 95% 区间、精确 McNemar、配对区块 Bootstrap，并做 BH-FDR 多重校正，防止「多试几次总有一次显著」。
- **确定性可复现**：所有随机路径固定种子，同输入必得同输出；奖级按开奖日期版本化，跨规则变更也能逐期正确结算。

**三条现成的接入路径（按投入从小到大）**

1. **调策略参数，直接用现成实验**：在首页「策略参数设置」改 16 项参数，然后跑 `/stats/verify`（留样核验）、`/stats/param-lab`（参数精确扫参）、`/stats/community-lab`（信号对撞）——不用写代码，就能看你的参数配置是否偏离精确理论。
2. **新增一个选号信号（约 50 行 Go）**：在 `internal/stats/community.go` 的 `CommunityMethods()` 注册一个信号，实现「给定历史窗口返回主/副球权重」；框架会自动把它纳入同一副球位去重、同一批留样、同一套泊松二项 + BH-FDR 检验，与现有 12 个信号同台对照。
3. **新增一个完整实验（后端 lab + 端点 + 页面）**：仿照 `internal/stats/cover_lab.go`（缩水对照）或 `split_lab.go`（拆单优化）写一个 `XxxLab(...) (*XxxLabResult, error)`，复用 `VerifyWithConfig`、`ExactTheoryOf`、`PayoutOdds`、`ComputeInference` 等公共件；再挂 `GET /api/v1/stats/xxx-lab`（router + handler + service 缓存各加几行），前端在 `web/src/views/Verify.vue` 或 `Community.vue` 加一张卡即可。

**看结果时避开三个坑**

- **先看 p 值与区间，再看点估计**：单次留样 46% 对理论 33% 可能只是波动（50 期 p=0.074）；样本放大到 500 期后回到 33.4% 对 32.93%（p=0.858）。样本量不够时不要下结论。
- **区分注级与期级**：单注概率由期望线性性锁死；若你的策略提高了「至少中一注」的期级概率，先确认它是不是靠注间负相关（覆盖/去重）而不是命中率——两者要用不同检验（期级 McNemar vs 命中差 Bootstrap）。
- **小心前视偏差**：任何用到当期或未来开奖数据构造信号的做法都会虚增表现（框架的 `leakage` 演示可把诚实 43.3% 抬到 100%）；筛选「最热号」「回测最优参数」再拿同一段数据评价，等于偷看答案。

**贡献一个新策略/实验**：在 GitHub 开 Issue 描述你的想法与口径，或直接提 PR（附单测，证明它能复现且不破坏现有测试）。`scripts/` 里的可复现实验脚本可作为模板。

## 目录结构

```
├── ARCHITECTURE.md       # 完整架构、口径与验证记录
├── main.go / embed.go    # 入口 / 内嵌前端
├── internal/
│   ├── lottery/          # 固定业务：球位规格、官方奖级、赔率（单一事实来源）
│   ├── strategy/         # 可变策略：16 参数、5 预设、持久化 Store
│   ├── stats/            # 纯函数统计引擎（audit/verify/exact/evaluate/cover/param_lab…）
│   ├── fetcher/ importer/# 官方源适配、CSV/Excel 解析
│   ├── service/ handler/ router/ model/ repository/ cache/ config/
├── web/                  # Vue 3 + TS + Element Plus + ECharts，dist 随仓库提交
├── scripts/              # 可复现实验脚本
├── testdata/             # 测试用 CSV 样本
└── data/                 # 运行时生成，已 gitignore
```

## 接口与验证

全部 API 位于 `/api/v1`，统一响应 `{ "code": 0, "message": "ok", "data": { ... } }`；完整清单见 `ARCHITECTURE.md` §7。常用端点：`/lotteries`、`/draws/recent`、`/draws/auto/update`、`/draws/check`、`/strategy/config`、`/stats/scope`、`/stats/verify`、`/stats/cover-lab`、`/stats/param-lab`、`/stats/community-lab`、`/stats/dantuo-lab`、`/stats/betting-lab`、`/stats/cover-exact`、`/stats/compound-exact`、`/stats/split-lab`、`/stats/chase-lab`、`/ledger/summary`。

```bash
CGO_ENABLED=1 go test -race ./...
go vet ./...
(cd web && npx tsc --noEmit && npx vite build)
CGO_ENABLED=1 go build -o caipiao.exe .
```

## 风险提示

- 自动抓取依赖官方公开接口，已限速但仍需关注来源协议与频率限制。
- 所有输出仅为历史统计与精确概率，不构成投注建议；浮动奖 ROI 依赖显式标注的参考奖金假设。
- 单机单进程设计；多实例部署需更换数据库并处理抓取锁。
