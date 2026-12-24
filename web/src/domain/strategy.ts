/**
 * 可变策略参数 —— 与后端 internal/strategy 同源（默认/预设/字段/钳制规则）
 *
 * 边界：官方规则在 domain/lottery；本模块只管「怎么选号」，不碰规格、奖级、赔率、复式档位。
 * 修改策略参数不影响抓取、统计、缓存、图表与奖级计算。
 */

export type StrategyKind = 'theory' | 'hot' | 'cold' | 'omit' | 'random'

export interface StrategyConfig {
  strategy: StrategyKind
  pick_count: number
  weight_floor: number
  sum_sigma: number
  span_quantile_lo: number
  span_quantile_hi: number
  hyper_sigma: number
  candidate_count: number
  shape_attempts: number
  diverse_weight_main: number
  diverse_weight_extra: number
  shape_penalty: number
  pool_keep: number
  distinct_extra: boolean
  band_min_per: number
  target_spread: number
}

export interface StrategyPreset {
  key: string
  name: string
  desc: string
  config: StrategyConfig
}

export type StrategyEffect = 'structural' | 'path' | 'sampling'

export interface StrategyField {
  key: keyof StrategyConfig
  label: string
  group: '策略' | '覆盖' | '形态' | '抽样'
  type: 'enum' | 'int' | 'float' | 'bool'
  min?: number
  max?: number
  step?: number
  options?: string[]
  desc: string
  /** 对期级中奖率的可证影响：structural=可证结构效应；path=只改随机路径（极差<0.02pp）；sampling=仅计算性能旋钮 */
  effect?: StrategyEffect
}

export const STRATEGY_LABELS: Record<StrategyKind, string> = {
  theory: '理论均衡',
  hot: '热号加权',
  cold: '冷号加权',
  omit: '遗漏加权',
  random: '随机对照',
}

export const DEFAULT_STRATEGY_CONFIG: StrategyConfig = {
  strategy: 'theory',
  pick_count: 5,
  weight_floor: 0.15,
  sum_sigma: 1.0,
  span_quantile_lo: 0.10,
  span_quantile_hi: 0.90,
  hyper_sigma: 1.0,
  candidate_count: 160,
  shape_attempts: 120,
  diverse_weight_main: 3.0,
  diverse_weight_extra: 1.0,
  shape_penalty: 0.5,
  pool_keep: 16,
  distinct_extra: true,
  band_min_per: 1,
  target_spread: 2.0,
}

const clamp = (v: number, lo: number, hi: number) => (Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : lo)
const clampInt = (v: number, lo: number, hi: number) => Math.round(clamp(v, lo, hi))

/** 逐字段钳制，与后端 Normalize 完全同源 */
export function normalizeStrategyConfig(raw: Partial<StrategyConfig> | null | undefined): StrategyConfig {
  const d = DEFAULT_STRATEGY_CONFIG
  const c = { ...d, ...(raw || {}) }
  const kinds: StrategyKind[] = ['theory', 'hot', 'cold', 'omit', 'random']
  if (!kinds.includes(c.strategy)) c.strategy = d.strategy
  c.pick_count = clampInt(c.pick_count, 1, 20)
  c.weight_floor = clamp(c.weight_floor, 0.01, 1)
  c.sum_sigma = clamp(c.sum_sigma, 0.3, 3)
  c.span_quantile_lo = clamp(c.span_quantile_lo, 0.01, 0.49)
  c.span_quantile_hi = clamp(c.span_quantile_hi, 0.51, 0.99)
  if (c.span_quantile_hi - c.span_quantile_lo < 0.02) {
    c.span_quantile_hi = clamp(c.span_quantile_lo + 0.02, 0.51, 0.99)
  }
  c.hyper_sigma = clamp(c.hyper_sigma, 0.3, 3)
  c.candidate_count = clampInt(c.candidate_count, 20, 600)
  c.shape_attempts = clampInt(c.shape_attempts, 20, 500)
  c.diverse_weight_main = clamp(c.diverse_weight_main, 0, 10)
  c.diverse_weight_extra = clamp(c.diverse_weight_extra, 0, 10)
  c.shape_penalty = clamp(c.shape_penalty, 0, 5)
  c.pool_keep = clampInt(c.pool_keep, 4, 64)
  c.distinct_extra = Boolean(c.distinct_extra)
  c.band_min_per = clampInt(c.band_min_per, 0, 3)
  c.target_spread = clamp(c.target_spread, 0, 8)
  return c
}

export const STRATEGY_PRESETS: StrategyPreset[] = [
  {
    key: 'balanced',
    name: '理论均衡（默认）',
    desc: '形态去偏 + 5 注并集分散 + 副球位去重',
    config: { ...DEFAULT_STRATEGY_CONFIG },
  },
  {
    key: 'tight',
    name: '窄形态约束',
    desc: '和值/奇偶/跨度收紧到更典型的中心区间',
    config: normalizeStrategyConfig({
      ...DEFAULT_STRATEGY_CONFIG,
      sum_sigma: 0.6,
      span_quantile_lo: 0.20,
      span_quantile_hi: 0.80,
      hyper_sigma: 0.6,
      shape_penalty: 1.0,
    }),
  },
  {
    key: 'wide',
    name: '宽覆盖组合',
    desc: '8 注单式、更大候选池，提高期级至少中一注概率',
    config: normalizeStrategyConfig({
      ...DEFAULT_STRATEGY_CONFIG,
      pick_count: 8,
      candidate_count: 400,
      shape_attempts: 200,
      diverse_weight_main: 4.0,
    }),
  },
  {
    key: 'omit',
    name: '遗漏加权',
    desc: '按当前遗漏加权选号，仅作结构化对照',
    config: normalizeStrategyConfig({ ...DEFAULT_STRATEGY_CONFIG, strategy: 'omit', weight_floor: 0.05 }),
  },
  {
    key: 'pure_random',
    name: '纯随机对照',
    desc: '均匀独立抽样、不去做重，用于基线比较',
    config: normalizeStrategyConfig({ ...DEFAULT_STRATEGY_CONFIG, strategy: 'random', distinct_extra: false }),
  },
]

export const STRATEGY_FIELDS: StrategyField[] = [
  { key: 'strategy', label: '策略类型', group: '策略', type: 'enum', options: ['theory', 'hot', 'cold', 'omit', 'random'], effect: 'path', desc: 'theory=形态去偏；hot/cold/omit=按统计加权；random=均匀对照' },
  { key: 'pick_count', label: '每期单式注数', group: '覆盖', type: 'int', min: 1, max: 20, step: 1, effect: 'structural', desc: '每期留样/推荐的单式注数；注数越多期级覆盖越高，成本线性增加' },
  { key: 'distinct_extra', label: '副球位去重', group: '覆盖', type: 'bool', effect: 'structural', desc: '蓝球/后区/特别号跨注尽量不重复；注级概率不变，提高期级至少中一注概率' },
  { key: 'diverse_weight_main', label: '主球位分散权重', group: '覆盖', type: 'float', min: 0, max: 10, step: 0.5, effect: 'path', desc: '贪心选注时主球位新增号码的权重' },
  { key: 'diverse_weight_extra', label: '副球位分散权重', group: '覆盖', type: 'float', min: 0, max: 10, step: 0.5, effect: 'path', desc: '贪心选注时副球位新增号码的权重' },
  { key: 'sum_sigma', label: '和值 σ 倍数', group: '形态', type: 'float', min: 0.3, max: 3, step: 0.1, effect: 'path', desc: '理论均衡时将和值约束在均值 ±Nσ；越小越贴近中心' },
  { key: 'span_quantile_lo', label: '跨度分位下界', group: '形态', type: 'float', min: 0.01, max: 0.49, step: 0.01, effect: 'path', desc: '跨度精确分布的分位下界（默认 P10）' },
  { key: 'span_quantile_hi', label: '跨度分位上界', group: '形态', type: 'float', min: 0.51, max: 0.99, step: 0.01, effect: 'path', desc: '跨度精确分布的分位上界（默认 P90）' },
  { key: 'hyper_sigma', label: '奇偶/大小 σ 倍数', group: '形态', type: 'float', min: 0.3, max: 3, step: 0.1, effect: 'path', desc: '超几何分布 ±Nσ 边界，规避全奇/全偶等扎堆形态' },
  { key: 'band_min_per', label: '复式三区间保底', group: '形态', type: 'int', min: 0, max: 3, step: 1, effect: 'path', desc: '复式号池在低/中/高三个区间各保底选码数' },
  { key: 'target_spread', label: '位选型目标跨度', group: '形态', type: 'float', min: 0, max: 8, step: 0.5, effect: 'path', desc: '3D/排列3 的和值目标覆盖总宽度（σ 单位，默认 2.0 即均值 ±1σ）' },
  { key: 'weight_floor', label: '权重保底', group: '抽样', type: 'float', min: 0.01, max: 1, step: 0.01, effect: 'sampling', desc: '热/冷/遗漏加权时每号最低权重，避免硬性排除' },
  { key: 'candidate_count', label: '候选池规模', group: '抽样', type: 'int', min: 20, max: 600, step: 20, effect: 'sampling', desc: '贪心选注前生成的候选数量；越大计算越慢' },
  { key: 'shape_attempts', label: '典型域尝试次数', group: '抽样', type: 'int', min: 20, max: 500, step: 20, effect: 'sampling', desc: '单注落入典型域的最大尝试次数' },
  { key: 'shape_penalty', label: '形态惩罚系数', group: '抽样', type: 'float', min: 0, max: 5, step: 0.1, effect: 'sampling', desc: '后端留样核验中形态偏离的扣分权重' },
  { key: 'pool_keep', label: '留样候选保留数', group: '抽样', type: 'int', min: 4, max: 64, step: 2, effect: 'sampling', desc: '后端留样每注从多少高分候选中挑选' },
]

export const EFFECT_META: Record<StrategyEffect, { label: string; desc: string; type: 'success' | 'info' | 'warning' }> = {
  structural: { label: '结构杠杆', desc: '有可证的期级中奖率影响', type: 'success' },
  path: { label: '路径型（极差<0.02pp）', desc: '只改变随机路径，不改变期级中奖率', type: 'info' },
  sampling: { label: '抽样/性能', desc: '只影响候选与计算量，不改变概率', type: 'warning' },
}
