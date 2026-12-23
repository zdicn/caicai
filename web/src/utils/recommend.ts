/**
 * 选号推荐方案 —— 理论组合配置（纯前端，确定性随机，可复现）
 *
 * 理论前提：每次开奖独立、每个合法组合等概率。因此不存在「提高单注中奖率」的选号法。
 * 理论组号的可证收益在两处：
 * 1. 单注去偏：让组合落在典型形态域（和值 ±1σ、跨度 10%~90% 分位、奇偶/大小超几何 ±1σ），
 *    规避人为扎堆（生日号、连号、全奇/全偶）带来的无意识偏差；
 * 2. 多注覆盖：5 注之间按「新增号码数」贪心最大化并集，严格降低相互重叠，
 *    从而提升「至少命中一注」的并集概率。复式按区间全覆盖分配名额。
 *
 * 输出：5 注单式 + 小复式 / 大复式两档（选号型）；5 注直选 + 定位胆 + 小/大定位复式（位选型）。
 * 复式的唯一可证收益：提高「本期至少中一注 / 中头奖」的期级概率（覆盖注数 × 单注概率，严格精确公式由后端给出）；
 * 单注中奖率与每元期望奖金恒定，成本随注数线性增加。
 * 数据源与统计页一致：各球位 frequency 接口的 BallStat（count / frequency / current_omit）。
 * 固定业务口径（价格、档位、组合数）统一来自 domain/lottery，与后端 internal/lottery 同源。
 */

import {
  TIER_ADDS,
  POSITIONAL_TIER_ADDS,
  TIER_KEYS,
  TIER_NAMES,
  POSITIONAL_TIER_NAMES,
  comb,
  poolSizes,
  positionalPoolSizes,
  countsOf,
  rangesOf,
  ticketCount,
} from '@/domain/lottery'
import {
  DEFAULT_STRATEGY_CONFIG,
  STRATEGY_LABELS,
  normalizeStrategyConfig,
  type StrategyConfig,
  type StrategyKind,
} from '@/domain/strategy'

/** 后端 /stats/compound-odds 返回的精确概率指标 */
export interface CompoundOddsTierLike {
  key: string
  name: string
  pool_sizes: number[]
  pick_counts: number[]
  combos: number
  cost: number
  jackpot_prob: number
  jackpot_odds: number
  any_prize_prob: number
  single_jackpot_prob: number
  single_any_prize_prob: number
  lift: number
  expected_win_tickets: number
  approx: boolean
}
export interface CompoundOddsLike {
  tiers: CompoundOddsTierLike[]
  note: string
}

export interface BallStatLike {
  number: number
  count: number
  frequency: number
  current_omit: number
  heat_level?: string
}

export interface BallSpecLike {
  name: string
  count: number
  max: number
  min: number
}

export type RecommendStrategy = StrategyKind

/** 单式：按球位分组的号码（与 balls 一一对应） */
export interface SinglePick {
  groups: number[][]
  numbers: number[] // groups 展平，便于复制
}

/** 复式：主球位复式 + 各副球位复式，combos 为完整注数 */
export interface CompoundPick {
  key: string // small / large
  label: string
  strategy: RecommendStrategy
  pick: number
  numbers: number[] // 主球位复式号码
  extra: number[][] // 副球位复式号码（与 balls.slice(1) 一一对应）
  extraPicks: number[] // 每注副球位需选个数
  combos: number
  odds?: CompoundOddsTierLike
}

/** 位选型定位复式 */
export interface PositionCompound {
  key: string // small / large
  label: string
  groups: number[][]
  combos: number
  odds?: CompoundOddsTierLike
}

/** 推荐结果 */
export interface RecommendResult {
  singles: SinglePick[]
  compounds: CompoundPick[]
  /** 位选型（3D/排列3）：定位胆（每位一个号，直选参考） */
  positionDan?: { name: string; numbers: number[] }[]
  positionCompound?: PositionCompound
  positionCompounds?: PositionCompound[]
  oddsNote?: string
  note: string
}

export const STRATEGY_META: Record<RecommendStrategy, { label: string; desc: string }> = {
  theory: { label: STRATEGY_LABELS.theory, desc: '形态去偏 + 注间覆盖最大化（默认）' },
  hot: { label: STRATEGY_LABELS.hot, desc: '按历史出现频率加权选号，追热' },
  cold: { label: STRATEGY_LABELS.cold, desc: '按出现频率反向加权，搏冷回补' },
  omit: { label: STRATEGY_LABELS.omit, desc: '按当前遗漏加权，久不出优先' },
  random: { label: STRATEGY_LABELS.random, desc: '均匀随机，与统计无关的对照组' },
}

/** 理论科学配置默认策略 */
export const DEFAULT_STRATEGY: RecommendStrategy = 'theory'

/** 单式注数默认基准（实际注数由策略参数 pick_count 决定） */
export const SINGLE_COUNT = 5

/** 两档复式：口径声明于 domain/lottery（与后端 internal/lottery 同源） */
export const COMPOUND_TIERS = TIER_KEYS

/* ---------- 内部工具 ---------- */

/** 确定性伪随机（mulberry32）：同 seed 同结果，可复现 */
function rng(seed: number): () => number {
  let a = seed >>> 0
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

function shuffle<T>(arr: T[], rand: () => number): T[] {
  const a = [...arr]
  for (let i = a.length - 1; i > 0; i--) {
    const j = Math.floor(rand() * (i + 1))
    ;[a[i], a[j]] = [a[j], a[i]]
  }
  return a
}

function pickUnique(arr: number[], k: number, rand: () => number): number[] {
  return shuffle(arr, rand).slice(0, k)
}

/** 按权重抽 k 个不重复号码（加权随机抽样，权重保底避免硬性排除） */
function weightedPick(balls: BallStatLike[], k: number, weights: number[], rand: () => number): number[] {
  const pool = balls.map((b, i) => ({ num: b.number, w: Math.max(0.01, weights[i] || 0.01) }))
  const picked: number[] = []
  while (picked.length < k && pool.length) {
    const total = pool.reduce((s, p) => s + p.w, 0)
    let r = rand() * total
    let idx = 0
    for (; idx < pool.length; idx++) {
      r -= pool[idx].w
      if (r <= 0) break
    }
    idx = Math.min(idx, pool.length - 1)
    picked.push(pool[idx].num)
    pool.splice(idx, 1)
  }
  return picked
}

/** 选号权重向量：归一化后按策略参数保底，避免最低/最高频号码被硬性排除 */
function buildWeights(balls: BallStatLike[], strategy: RecommendStrategy, cfg: StrategyConfig): number[] {
  const n = balls.length
  const cnt = (arr: number[]) => {
    const mn = Math.min(...arr)
    const mx = Math.max(...arr)
    return arr.map((v) => (mx === mn ? 1 : (v - mn) / (mx - mn)))
  }
  const floor = cfg.weight_floor
  switch (strategy) {
    case 'hot':
      return cnt(balls.map((b) => b.count)).map((w) => w + floor)
    case 'cold':
      return cnt(balls.map((b) => -b.count)).map((w) => w + floor)
    case 'omit':
      return cnt(balls.map((b) => b.current_omit)).map((w) => w + floor)
    default:
      return new Array(n).fill(1)
  }
}

/** 组合数 C(n,k) */
const c = comb

/** 由球位规格取号码全集 */
function poolOf(spec: BallSpecLike): number[] {
  const out: number[] = []
  for (let n = spec.min; n <= spec.max; n++) out.push(n)
  return out
}

/* ---------- 理论推导：精确分布与典型组合域 ---------- */

interface Theory {
  pick: number
  sumMean: number
  sumSigma: number
  spanLo: number
  spanHi: number
  oddLo: number
  oddHi: number
  bigLo: number
  bigHi: number
  mid: number
  bands: { lo: number; hi: number }[]
  sumMult: number
}

/**
 * 无放回抽样从连续区间 1..N 取 k 个，跨度 span=s 的组合数为 (N-s)·C(s-1,k-2)。
 * 按策略参数取累计 loQ 与 hiQ 分位，作为典型跨度区间。
 */
function spanQuantiles(n: number, k: number, loQ: number, hiQ: number): [number, number] {
  if (k < 2 || k > n) return [0, Math.max(0, n - 1)]
  const total = c(n, k)
  const counts: { s: number; cnt: number }[] = []
  for (let s = k - 1; s <= n - 1; s++) {
    counts.push({ s, cnt: (n - s) * c(s - 1, k - 2) })
  }
  let acc = 0
  let lo = counts[0].s
  let hi = counts[counts.length - 1].s
  for (const item of counts) {
    acc += item.cnt
    if (acc >= total * loQ) {
      lo = item.s
      break
    }
  }
  acc = 0
  for (const item of counts) {
    acc += item.cnt
    if (acc >= total * hiQ) {
      hi = item.s
      break
    }
  }
  return [lo, hi]
}

/** 超几何 ±Nσ 整数边界，且排除全 0 / 全 k 的极端结构 */
function hyperBounds(n: number, m: number, k: number, mult: number): [number, number] {
  if (m <= 0 || m >= n) return [1, k - 1]
  const p = m / n
  const mu = k * p
  const sigma = Math.sqrt((k * p * (1 - p) * (n - k)) / Math.max(1, n - 1)) * mult
  const lo = Math.max(1, Math.floor(mu - sigma))
  const hi = Math.min(k - 1, Math.ceil(mu + sigma))
  return [lo, Math.max(lo, hi)]
}

/** 由球位配置与策略参数推导典型组合域（无放回抽样口径） */
function theoryOf(head: BallSpecLike, cfg: StrategyConfig): Theory {
  const n = head.max - head.min + 1
  const pick = head.count
  // 无放回：Var(sum) = k(N-k)(N+1)/12，E[span] = (k-1)(N+1)/(k+1)
  const sumMean = (pick * (head.min + head.max)) / 2
  const sumSigma = Math.sqrt((pick * (n - pick) * (n + 1)) / 12)
  const [spanLo, spanHi] = spanQuantiles(n, pick, cfg.span_quantile_lo, cfg.span_quantile_hi)
  const mid = Math.floor((head.min + head.max) / 2)
  let oddCnt = 0
  let bigCnt = 0
  for (let v = head.min; v <= head.max; v++) {
    if (v % 2 === 1) oddCnt++
    if (v > mid) bigCnt++
  }
  const [oddLo, oddHi] = hyperBounds(n, oddCnt, pick, cfg.hyper_sigma)
  const [bigLo, bigHi] = hyperBounds(n, bigCnt, pick, cfg.hyper_sigma)
  const bands: { lo: number; hi: number }[] = []
  for (let i = 0; i < 3; i++) {
    const lo = head.min + Math.floor((i * n) / 3)
    const hi = i === 2 ? head.max : head.min + Math.floor(((i + 1) * n) / 3) - 1
    bands.push({ lo, hi })
  }
  return { pick, sumMean, sumSigma, spanLo, spanHi, oddLo, oddHi, bigLo, bigHi, mid, bands, sumMult: cfg.sum_sigma }
}

interface ComboShape {
  odd: number
  big: number
  span: number
  sum: number
}

function shapeOf(nums: number[], th: Theory): ComboShape {
  const odd = nums.filter((n) => n % 2 === 1).length
  const big = nums.filter((n) => n > th.mid).length
  const sorted = [...nums].sort((a, b) => a - b)
  return { odd, big, span: sorted[sorted.length - 1] - sorted[0], sum: nums.reduce((s, n) => s + n, 0) }
}

/** 典型组合域：和值 ±Nσ、跨度配置分位、奇偶/大小超几何 ±Nσ */
function shapeOk(s: ComboShape, th: Theory): boolean {
  return (
    s.span >= th.spanLo &&
    s.span <= th.spanHi &&
    s.sum >= th.sumMean - th.sumSigma * th.sumMult &&
    s.sum <= th.sumMean + th.sumSigma * th.sumMult &&
    s.odd >= th.oddLo &&
    s.odd <= th.oddHi &&
    s.big >= th.bigLo &&
    s.big <= th.bigHi
  )
}

/** 理论均衡单注：无偏采样并过滤到典型组合域 */
function smartSingle(pool: number[], th: Theory, rand: () => number, cfg: StrategyConfig): number[] {
  for (let i = 0; i < cfg.shape_attempts; i++) {
    const nums = pickUnique(pool, th.pick, rand).sort((a, b) => a - b)
    if (shapeOk(shapeOf(nums, th), th)) return nums
  }
  return pickUnique(pool, th.pick, rand).sort((a, b) => a - b)
}

/** 复式名额分配：三区间各保底配置码数，剩余按段容量比例分配 */
function allocateByBand(segs: { lo: number; hi: number; nums: number[] }[], need: number, minPer: number): number[] {
  const cap = segs.map((s) => s.nums.length)
  const per = [minPer, minPer, minPer].map((v, i) => Math.min(v, cap[i]))
  const totalCap = cap.reduce((s, x) => s + x, 0) || 1
  let remain = Math.max(0, need - per.reduce((s, x) => s + x, 0))
  for (let i = 0; i < 3 && remain > 0; i++) {
    const share = Math.max(0, Math.round((cap[i] / totalCap) * remain))
    const add = Math.min(share, remain, Math.max(0, cap[i] - per[i]))
    per[i] += add
    remain -= add
  }
  while (remain > 0) {
    let added = false
    for (let i = 0; i < 3 && remain > 0; i++) {
      if (per[i] < cap[i]) {
        per[i]++
        remain--
        added = true
      }
    }
    if (!added) break
  }
  return per
}

/** 理论均衡复式：三段全覆盖，段内按策略抽码 */
function smartCompound(
  th: Theory,
  need: number,
  strategy: RecommendStrategy,
  perPos: BallStatLike[],
  rand: () => number,
  cfg: StrategyConfig
): number[] {
  const segs = th.bands.map(({ lo, hi }) => ({
    lo,
    hi,
    nums: Array.from({ length: hi - lo + 1 }, (_, i) => lo + i),
  }))
  const per = allocateByBand(segs, need, cfg.band_min_per)
  const out: number[] = []
  for (let i = 0; i < 3; i++) {
    const { lo, hi, nums } = segs[i]
    const k = Math.min(per[i], nums.length)
    if (k <= 0) continue
    const stat = perPos.filter((b) => b.number >= lo && b.number <= hi)
    if (strategy !== 'theory' && strategy !== 'random' && stat.length >= k) {
      out.push(...weightedPick(stat, k, buildWeights(stat, strategy, cfg), rand))
    } else {
      out.push(...pickUnique(nums, k, rand))
    }
  }
  return out.sort((a, b) => a - b)
}

/** 从某个球位取一组号码（按策略） */
function pickFromSpec(
  spec: BallSpecLike,
  stats: BallStatLike[],
  k: number,
  strategy: RecommendStrategy,
  rand: () => number,
  cfg: StrategyConfig
): number[] {
  const clamped = Math.max(1, Math.min(k, spec.max - spec.min + 1))
  if (stats.length && strategy !== 'theory' && strategy !== 'random') {
    const valid = stats.filter((b) => b.number >= spec.min && b.number <= spec.max)
    if (valid.length >= clamped) {
      return weightedPick(valid, clamped, buildWeights(valid, strategy, cfg), rand).sort((a, b) => a - b)
    }
  }
  return pickUnique(poolOf(spec), clamped, rand).sort((a, b) => a - b)
}

interface Candidate {
  main: number[]
  extra: number[][]
}

/** 构造候选池：每注按当前策略抽样（theory 主球位落在典型域，副球位理论均匀） */
function buildCandidates(
  head: BallSpecLike,
  extras: BallSpecLike[],
  th: Theory,
  perPos: BallStatLike[][],
  strategy: RecommendStrategy,
  rand: () => number,
  count: number,
  cfg: StrategyConfig
): Candidate[] {
  const mainPool = perPos[0].length
    ? perPos[0].map((b) => b.number).filter((n) => n >= head.min && n <= head.max)
    : poolOf(head)
  const pool = mainPool.length >= th.pick ? mainPool : poolOf(head)
  const out: Candidate[] = []
  for (let i = 0; i < count; i++) {
    const main =
      strategy === 'theory'
        ? smartSingle(pool, th, rand, cfg)
        : pickFromSpec(head, perPos[0], head.count, strategy, rand, cfg)
    const extra = extras.map((spec, j) => pickFromSpec(spec, perPos[j + 1] || [], spec.count, strategy, rand, cfg))
    out.push({ main, extra })
  }
  return out
}

/**
 * 贪心最大化多注并集覆盖：每轮选「新增主球位号码数 × 主权重 + 新增副球位号码数 × 副权重」最大的候选。
 * 这是多注选号唯一可严格证明的理论收益：降低注间重叠 → 增大「至少中一注」的并集。
 */
function selectDiverse(cands: Candidate[], extrasCount: number, rand: () => number, cfg: StrategyConfig): Candidate[] {
  const chosen: Candidate[] = []
  const usedMain = new Set<number>()
  const usedExtra = extrasCount ? Array.from({ length: extrasCount }, () => new Set<number>()) : []
  const pool = [...cands]
  for (let i = 0; i < cfg.pick_count && pool.length; i++) {
    let bestIdx = 0
    let bestScore = -Infinity
    for (let j = 0; j < pool.length; j++) {
      const cand = pool[j]
      const gainMain = cand.main.filter((n) => !usedMain.has(n)).length
      let gainExtra = 0
      cand.extra.forEach((grp, gi) => {
        for (const n of grp) if (!usedExtra[gi].has(n)) gainExtra++
      })
      const score = gainMain * cfg.diverse_weight_main + gainExtra * cfg.diverse_weight_extra + rand() * 0.01
      if (score > bestScore) {
        bestScore = score
        bestIdx = j
      }
    }
    const best = pool.splice(bestIdx, 1)[0]
    chosen.push(best)
    best.main.forEach((n) => usedMain.add(n))
    best.extra.forEach((grp, gi) => grp.forEach((n) => usedExtra[gi].add(n)))
  }
  return chosen
}

/**
 * 副球位去重分散：5 注尽量覆盖不同蓝球/后区/特别号。
 * 数学依据：注级中奖率由每注边际分布决定、与注间相关性无关；
 * 让副球位负相关可提高「至少一注中奖」的期级概率，且完全不依赖历史数据。
 */
function applyDistinctExtra(rand: () => number, picked: Candidate[], extras: BallSpecLike[]): void {
  if (!picked.length || !extras.length) return
  extras.forEach((spec, j) => {
    const pool = poolOf(spec)
    for (let i = pool.length - 1; i > 0; i--) {
      const k = Math.floor(rand() * (i + 1))
      ;[pool[i], pool[k]] = [pool[k], pool[i]]
    }
    const k = Math.min(spec.count, pool.length)
    picked.forEach((cand, idx) => {
      const g: number[] = []
      for (let t = 0; t < k; t++) g.push(pool[(idx * k + t) % pool.length])
      const seen = new Set(g)
      for (let t = 0; g.length < k && t < pool.length; t++) {
        if (!seen.has(pool[t])) {
          g.push(pool[t])
          seen.add(pool[t])
        }
      }
      cand.extra[j] = g.sort((a, b) => a - b)
    })
  })
}

/* ---------- 推荐生成（理论科学配置） ---------- */

/**
 * @param statsByPosition 各球位 frequency 统计（下标与 balls 对应）；传入一维数组时视为仅主球位统计
 */
export function recommend(
  lotteryName: string,
  balls: BallSpecLike[],
  statsByPosition: BallStatLike[] | BallStatLike[][],
  strategy: RecommendStrategy,
  seed: number,
  odds?: CompoundOddsLike | null,
  rawCfg?: StrategyConfig | null
): RecommendResult | null {
  if (!balls.length) return null
  const cfg = normalizeStrategyConfig({ ...(rawCfg || {}), strategy })
  const perPos: BallStatLike[][] = Array.isArray(statsByPosition[0])
    ? (statsByPosition as BallStatLike[][])
    : balls.map((_, i) => (i === 0 ? (statsByPosition as BallStatLike[]) : []))
  if (!perPos[0]?.length) return null
  const rand = rng(seed)
  const head = balls[0]
  const extras = balls.slice(1)

  const note =
    cfg.strategy === 'theory'
      ? `理论均衡${cfg.distinct_extra ? ' + 副球位去重' : ''}：单注落在和值 ±${cfg.sum_sigma}σ、跨度 ${(cfg.span_quantile_lo * 100).toFixed(0)}%~${(cfg.span_quantile_hi * 100).toFixed(0)}% 分位、奇偶/大小超几何 ±${cfg.hyper_sigma}σ 的典型域；${cfg.pick_count} 注主球位并集分散${cfg.distinct_extra ? '，蓝球/后区/特别号互不重复' : ''}，提高「至少一注中奖」的期级概率（单注等概率，注级概率不变，非预测）`
      : `${STRATEGY_META[cfg.strategy].label}：按策略参数生成 ${cfg.pick_count} 注覆盖；独立抽样下次概率不变，仅作结构化参考`

  // ===== 选号型（双色球/大乐透/七乐彩）：主球位 count > 1 =====
  if (head.count > 1) {
    const th = theoryOf(head, cfg)
    const cands = buildCandidates(head, extras, th, perPos, cfg.strategy, rand, cfg.candidate_count, cfg)
    const picked = selectDiverse(cands, extras.length, rand, cfg)
    if (cfg.distinct_extra) applyDistinctExtra(rand, picked, extras)
    const singles: SinglePick[] = picked.map((item) => {
      const groups = [item.main, ...item.extra]
      return { groups, numbers: groups.flat() }
    })

    // 两档复式：档位与号池口径来自 domain/lottery，与后端精确概率同源
    const tierOdds = (odds?.tiers || []).filter((t) => !t.pool_sizes?.length || t.pool_sizes.length === balls.length)
    const compounds: CompoundPick[] = COMPOUND_TIERS.map((key, ti) => {
      const add = TIER_ADDS[ti]
      const sizes = tierOdds[ti]?.pool_sizes || poolSizes(add, countsOf(balls), rangesOf(balls))
      const main = smartCompound(th, sizes[0], cfg.strategy, perPos[0], rand, cfg)
      const extra = extras.map((spec, i) =>
        pickFromSpec(spec, perPos[i + 1] || [], sizes[i + 1] || spec.count + add, cfg.strategy, rand, cfg)
      )
      const extraPicks = extras.map((spec) => spec.count)
      const totalCombos = ticketCount([main.length, ...extra.map((g) => g.length)], [head.count, ...extraPicks])
      return {
        key,
        label: tierOdds[ti]?.name || TIER_NAMES[ti],
        strategy: cfg.strategy,
        pick: head.count,
        numbers: main,
        extra,
        extraPicks,
        combos: totalCombos,
        odds: tierOdds[ti],
      }
    })

    return { singles, compounds, oddsNote: odds?.note, note }
  }

  // ===== 位选型（3D / 排列3）：多位各取 1 个号 =====
  // theory：按和值目标跨度（默认 ±1σ）均匀分 cfg.pick_count 档，同列不重复
  let singles: SinglePick[] = []
  let positionDan: { name: string; numbers: number[] }[]
  let positionCompounds: PositionCompound[] = []

  const n = head.max - head.min + 1
  const sigma = Math.sqrt((balls.length * (n - balls.length) * (n + 1)) / 12)
  const meanSum = balls.reduce((s, b) => s + (b.min + b.max) / 2, 0)
  const count = cfg.pick_count

  if (cfg.strategy === 'theory') {
    const targets = Array.from({ length: count }, (_, i) =>
      count === 1 ? meanSum : meanSum + (-cfg.target_spread / 2 + (cfg.target_spread * i) / (count - 1)) * sigma
    )
    const used = balls.map(() => new Set<number>())
    singles = targets.map((target) => {
      let best: number[] = []
      let bestDiff = Infinity
      for (let t = 0; t < 80; t++) {
        const candidate = balls.map((spec, j) => {
          const avail = poolOf(spec).filter((num) => !used[j].has(num))
          const pool = avail.length ? avail : poolOf(spec)
          return pool[Math.floor(rand() * pool.length)]
        })
        const diff = Math.abs(candidate.reduce((s, num) => s + num, 0) - target)
        if (diff < bestDiff) {
          bestDiff = diff
          best = candidate
          if (diff === 0) break
        }
      }
      best.forEach((num, j) => used[j].add(num))
      return { groups: best.map((num) => [num]), numbers: best }
    })
    positionDan = balls.map((spec) => {
      const mid = Math.floor((spec.min + spec.max) / 2)
      const near = poolOf(spec).filter((num) => Math.abs(num - mid) <= 1)
      const pool = near.length ? near : poolOf(spec)
      return { name: spec.name, numbers: [pool[Math.floor(rand() * pool.length)]] }
    })
  } else {
    // 其余策略：按统计加权逐位轮转取号，避免多注完全重复
    const sequences = balls.map((spec, i) => {
      const stat = perPos[i] || []
      if (cfg.strategy === 'random' || !stat.length) return shuffle(poolOf(spec), rand)
      const order: number[] = []
      const rest = stat.filter((b) => b.number >= spec.min && b.number <= spec.max)
      const pool = rest.length ? rest : stat
      const weights = buildWeights(pool, cfg.strategy, cfg)
      const len = Math.min(count, spec.max - spec.min + 1)
      for (let j = 0; j < len; j++) {
        const p = weightedPick(pool, 1, weights, rand)[0]
        order.push(p)
        const idx = pool.findIndex((b) => b.number === p)
        if (idx >= 0) {
          pool.splice(idx, 1)
          weights.splice(idx, 1)
        }
      }
      return order
    })
    const seen = new Set<string>()
    let idx = 0
    for (let attempts = 0; singles.length < count && attempts < count * 20; attempts++) {
      const groups = balls.map((_, j) => [sequences[j][idx % sequences[j].length]])
      const numbers = groups.flat()
      const key = numbers.join(',')
      idx++
      if (seen.has(key) && singles.length < count - 1) continue
      seen.add(key)
      singles.push({ groups, numbers })
    }
    positionDan = balls.map((spec, i) => {
      const stat = perPos[i] || []
      const num = !stat.length
        ? sequences[i][0]
        : pickFromSpec(spec, stat, 1, cfg.strategy, rand, cfg)[0]
      return { name: spec.name, numbers: [num] }
    })
  }

  // 定位复式两档：每位 2 码（小）/ 3 码（大），奇偶尽量均衡；档位口径来自 domain/lottery
  const tierOdds = (odds?.tiers || []).filter((t) => !t.pool_sizes?.length || t.pool_sizes.length === balls.length)
  positionCompounds = COMPOUND_TIERS.map((key, ti) => {
    const pools = tierOdds[ti]?.pool_sizes || positionalPoolSizes(POSITIONAL_TIER_ADDS[ti], rangesOf(balls))
    const groups = balls.map((spec, gi) => {
      const m = pools[gi]
      const pool = poolOf(spec)
      const odd = shuffle(pool.filter((num) => num % 2 === 1), rand)
      const even = shuffle(pool.filter((num) => num % 2 === 0), rand)
      const oddNeed = rand() < 0.5 ? Math.ceil(m / 2) : Math.floor(m / 2)
      const evenNeed = m - oddNeed
      const out: number[] = []
      if (odd.length >= oddNeed && even.length >= evenNeed) {
        out.push(...odd.slice(0, oddNeed), ...even.slice(0, evenNeed))
      } else {
        out.push(...pickUnique(pool, m, rand))
      }
      return out.sort((a, b) => a - b)
    })
    return {
      key,
      label: tierOdds[ti]?.name || POSITIONAL_TIER_NAMES[ti],
      groups,
      combos: ticketCount(groups.map((g) => g.length), countsOf(balls)),
      odds: tierOdds[ti],
    }
  })

  return {
    singles,
    compounds: [],
    positionDan,
    positionCompound: positionCompounds[0],
    positionCompounds,
    oddsNote: odds?.note,
    note: `${STRATEGY_META[cfg.strategy].label}：按位独立取号，${count} 注直选 + 定位胆 + 小/大定位复式；每期独立随机，仅供参考`,
  }
}

/** 生成新的随机种子（换一组） */
export function newSeed(): number {
  return Math.floor(Math.random() * 0x7fffffff)
}
