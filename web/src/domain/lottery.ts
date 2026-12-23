/**
 * 固定业务规则（前端单一事实来源，与后端 internal/lottery 严格同源）。
 *
 * 仅放不随统计窗口、界面或策略变化的客观规则：每注价格、小/大复式档位口径、
 * 组合数与成本公式。官方奖级与奖金表以后端 /stats/payout、/stats/compound-odds
 * 返回为准，不在前端重复维护。
 */

/** 每注单式投注金额（元） */
export const TICKET_PRICE = 2

/** 小复式 / 大复式：各球位在每注取号数基础上增加的选号个数 */
export const TIER_ADDS = [1, 2] as const

/** 位选型（3D/排列3）定位复式：每位取 2 码（小）/ 3 码（大） */
export const POSITIONAL_TIER_ADDS = [2, 3] as const

/** 与 TIER_ADDS 一一对应的档位 key 与名称 */
export const TIER_KEYS = ['small', 'large'] as const
export const TIER_NAMES = ['小复式', '大复式'] as const
export const POSITIONAL_TIER_NAMES = ['定位小复式', '定位大复式'] as const

/** 组合数 C(n,k)，越界返回 0 */
export function comb(n: number, k: number): number {
  if (k < 0 || k > n || n < 0) return 0
  const kk = Math.min(k, n - k)
  let r = 1
  for (let i = 1; i <= kk; i++) r = (r * (n - kk + i)) / i
  return Math.round(r)
}

/** 按每注 2 元计算投入成本 */
export function ticketCost(combos: number): number {
  return combos * TICKET_PRICE
}

/** 各球位号段长度（n_i = max - min + 1） */
export function rangesOf(balls: { max: number; min: number }[]): number[] {
  return balls.map((b) => b.max - b.min + 1)
}

/** 各球位每注取号数（k_i） */
export function countsOf(balls: { count: number }[]): number[] {
  return balls.map((b) => b.count)
}

/** 全组合数 ∏ C(n_i, k_i) */
export function totalCombos(counts: number[], ranges: number[]): number {
  return counts.reduce((acc, k, i) => acc * comb(ranges[i], k), 1)
}

/** 按「每注取号数 + add」生成复式号池长度（不超过号段长度） */
export function poolSizes(add: number, counts: number[], ranges: number[]): number[] {
  return counts.map((k, i) => Math.min(k + add, ranges[i]))
}

/** 位选型定位复式：每位选 add 码（不超过号段长度） */
export function positionalPoolSizes(add: number, ranges: number[]): number[] {
  return ranges.map((n) => Math.min(add, n))
}

/** 复式号池覆盖的完整注数 ∏ C(m_i, k_i) */
export function ticketCount(pools: number[], counts: number[]): number {
  return pools.reduce((acc, m, i) => acc * comb(m, counts[i]), 1)
}
