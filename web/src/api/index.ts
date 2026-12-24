import axios from 'axios'
import { ElMessage } from 'element-plus'
import type { StrategyConfig } from '@/domain/strategy'

const http = axios.create({
  baseURL: '/api/v1',
  timeout: 30000,
})

// 统计类接口统一注入全局统计区间（window），保持所有分析页口径一致
let activeWindow: () => string = () => 'effective'
export function setWindowProvider(fn: () => string) {
  activeWindow = fn
}
export function getActiveWindow(): string {
  return activeWindow()
}
http.interceptors.request.use((config) => {
  if (config.url?.startsWith('/stats/')) {
    config.params = { window: activeWindow(), ...config.params }
  }
  return config
})

http.interceptors.response.use(
  (res) => {
    const body = res.data
    if (body && body.code !== 0) {
      ElMessage.error(body.message || '请求失败')
      return Promise.reject(new Error(body.message))
    }
    return body.data
  },
  (err) => {
    ElMessage.error(err.message || '网络错误')
    return Promise.reject(err)
  }
)

export interface Lottery {
  code: string
  name: string
  source: string
  sort: number
  effective_from: string
  balls: { name: string; count: number; max: number; min: number }[]
}

export interface Draw {
  id: number
  lottery_code: string
  issue: string
  draw_date: string
  numbers: string
  special: string
  raw: string
}

export interface BallStat {
  number: number
  count: number
  frequency: number
  current_omit: number
  max_omit: number
  avg_omit: number
  heat_level: 'hot' | 'warm' | 'cold'
}

export interface StatsResult {
  lottery_code: string
  lottery_name: string
  total_draws: number
  position: number
  balls: BallStat[]
}

export interface TrendPos {
  position: number
  name: string
  numbers: number[]
  rows: { issue: string; date: string; numbers: number[] }[]
}

export interface TrendResult {
  lottery_code: string
  lottery_name: string
  total_draws: number
  positions: TrendPos[]
}

export interface TimePoint {
  label: string
  draws: number
  sum_avg: number
  span_avg: number
  odd_ratio: number
  big_ratio: number
}
export interface TimeTheory {
  sum_mean: number
  sum_sigma: number
  span_mean: number
  odd_mean: number
  big_mean: number
}
export interface TimeTrendResult {
  lottery_code: string
  lottery_name: string
  scope: string        // year / month / recent30 / recent100 / day
  range_label: string  // "2026年" / "2026-12" / "近 30 期" / "2026-12-23"
  anchor_date: string  // 最新开奖日期
  bucket: string       // month / window / issue
  bucket_label: string // "月" / "每5期" / "每10期" / "期"
  total_draws: number  // 范围内期数
  theory: TimeTheory   // 理论基线
  points: TimePoint[]
}

export interface ShapeDist { label: string; count: number; ratio: number }
export interface ShapeResult {
  lottery_code: string
  total_draws: number
  shape_dist: ShapeDist[]
  size_dist: ShapeDist[]
  odd_avg: number
  big_avg: number
}

export interface ComboItem { label: string; count: number; ratio: number }
export interface ComboResult {
  lottery_code: string
  total_draws: number
  consecutive: ComboItem[]
  repeat: ComboItem[]
  span: ComboItem[]
}

export interface ChiSqDetail {
  number: number
  count: number
  expected: number
  deviation: number
  z_score: number
}
export interface ChiSquareResult {
  lottery_code: string
  position: number
  total_draws: number
  total_obs: number
  expected: number
  chi_sq: number
  df: number
  p_value: number
  conclusion: string
  balls: ChiSqDetail[]
}

export interface BallDeviation {
  number: number
  count: number
  expected: number
  ratio: number
  deviation: number
  heat_level: 'hot' | 'warm' | 'cold'
}
export interface DeviationResult {
  lottery_code: string
  total_draws: number
  balls: BallDeviation[]
}

export interface RollingBall {
  number: number
  rates: number[]
  avg: number
}
export interface RollingResult {
  lottery_code: string
  total_draws: number
  window_size: number
  balls: RollingBall[]
}

export interface SumDistResult {
  lottery_code: string
  total_draws: number
  sum_dist: ComboItem[]
  span_dist: ComboItem[]
  sum_mean: number
  sum_theoret: number
  span_mean: number
  span_std: number
}

export interface BacktestRow { issue: string; date: string; hit: number; tick: number[] }
export interface BacktestSummary { total_tickets: number; avg_hit: number; max_hit: number; full_count: number }
export interface BacktestResult {
  lottery_code: string
  total_draws: number
  train_periods: number
  test_periods: number
  strategy: string
  theoret: number
  summary: BacktestSummary
  dist: ComboItem[]
  per_period: BacktestRow[]
}

export interface VerifyPick {
  groups: number[][]
  main_hit: number
  extra_hit: number
  hit: number
  prize: string
  rank: number
  payout: number
  floating: boolean
}
export interface CompoundRoundStat {
  key: string
  name: string
  combos: number
  cost: number
  payout: number
  floating_payout: number
  win_tickets: number
  best_prize: string
  best_rank: number
  won: boolean
  jackpot: boolean
}
export interface CompoundVerifyTier {
  key: string
  name: string
  combos: number
  cost_per_draw: number
  total_tickets: number
  win_tickets: number
  hit_rate: number
  won_rounds: number
  round_win_rate: number
  jackpot_rounds: number
  theoretical_any_prob: number
  theoretical_jackpot_prob: number
  total_cost: number
  total_payout: number
  floating_payout: number
  actual_roi: number
  fixed_roi: number
  reference_roi: number
  expected_payout: number
}
export interface InferenceResult {
  wilson_round_win_ci: [number, number]
  random_round_win_ci: [number, number]
  mcnemar_b: number
  mcnemar_c: number
  mcnemar_p: number
  bootstrap_ci: [number, number]
  block_size: number
  round_win_significant: boolean
  hit_diff_significant: boolean
  significant: boolean
  exact_theory_p: number
  exact_theory_expected: number
  exact_theory_verdict: string
  verdict: string
}
export interface VerifyRound {
  index: number
  issue: string
  date: string
  train_draws: number
  actual: number[][]
  picks: VerifyPick[]
  best_hit: number
  best_prize: string
  won: boolean
  random_hits: number
  random_won: boolean
  exact_win_prob: number
  cost: number
  payout: number
  floating_payout: number
  compound?: CompoundRoundStat[]
}
export interface VerifySummary {
  total_picks: number
  won_picks: number
  won_rounds: number
  hit_rate: number
  round_win_rate: number
  jackpot_rounds: number
  best_hit: number
  avg_hit: number
  expected_per_pick: number
  random_avg_hit: number
  random_hit_rate: number
  random_won_rounds: number
  random_round_win_rate: number
  exact_round_win_prob: number
  exact_random_round_win_prob: number
  independent_round_win_prob: number
  structure_gain: number
  exact_expected_wins: number
  exact_theory_z: number
  exact_theory_p: number
  hit_diff: number
  hit_z: number
  prize_counts: Record<string, number>
  total_cost: number
  total_payout: number
  floating_payout: number
  actual_roi: number
  fixed_roi: number
  reference_roi: number
}
export interface ParamLabRow {
  label: string
  param: string
  value: string
  pick_count: number
  cost: number
  exact_round_win_prob: number
  independent_prob: number
  structure_gain: number
  delta_pp: number
  coverage_per_yuan: number
  expected_tickets: number
  approximate_count: number
}

export interface ParamLabResult {
  lottery_code: string
  lottery_name: string
  cutoffs: string[]
  baseline: ParamLabRow
  pure_random: ParamLabRow
  expected_roi: number
  fixed_roi: number
  rows: ParamLabRow[]
  param_span_pp: Record<string, number>
  most_sensitive: string[]
  conclusion: string
  note: string
}

export interface VerifyResult {
  lottery_code: string
  lottery_name: string
  window: string
  strategy: string
  strategy_config: StrategyConfig
  pick_count: number
  rounds: number
  total_draws: number
  from: string
  to: string
  prize_rule: string
  prize_versions: Record<string, number>
  prize_approx: boolean
  inference: InferenceResult
  summary: VerifySummary
  periods: VerifyRound[]
  compound?: CompoundVerifyTier[]
}

export interface CoverGuaranteeStat {
  pool_size: number
  draw_count: number
  keep_main: number
  total_candidates: number
  total_targets: number
  min_tickets_lower: number
  greedy_tickets: number
  coverage: number
  guaranteed: boolean
  premise_theory_prob: number
  premise_expected: number
  premise_observed: number
  guaranteed_observed: number
  single_keep_prob: number
}
export interface CoverSchemeSummary {
  key: string
  name: string
  won_rounds: number
  won_picks: number
  total_picks: number
  round_win_rate: number
  hit_rate: number
  wilson_95: [number, number]
  total_cost: number
  total_payout: number
  actual_roi: number
  vs_random_mcnemar_p: number
  vs_pool_random_mcnemar_p: number
  vs_random_bootstrap_ci: [number, number]
  premise_hits: number
  guaranteed_hits: number
  exact_round_win_prob: number
  exact_expected_wins: number
  exact_theory_p: number
  inference: InferenceResult
}
export interface CoverLabResult {
  lottery_code: string
  lottery_name: string
  from: string
  to: string
  rounds: number
  ticket_budget: number
  pool_mode: string
  prize_versions: Record<string, number>
  prize_rule: string
  guarantee: CoverGuaranteeStat
  schemes: CoverSchemeSummary[]
  conclusion: string
}

export interface LedgerEntry {
  id: number
  lottery_code: string
  cutoff_issue: string
  target_issue: string
  target_date: string
  cutoff_draws: number
  strategy: string
  config_hash: string
  picks: number[][][]
  pick_count: number
  exact_win_prob: number
  status: 'pending' | 'settled'
  won: boolean
  best_rank: number
  best_prize: string
  win_tickets: number
  cost: number
  payout: number
  floating_payout: number
  settled_issue: string
  actual_numbers: string
  settled_at: string | null
  created_at: string
}
export interface LedgerSummary {
  lottery_code: string
  pending_count: number
  settled_count: number
  won_rounds: number
  round_win_rate: number
  wilson_ci: [number, number]
  exact_expected_wins: number
  exact_theory_p: number
  total_picks: number
  win_tickets: number
  hit_rate: number
  total_cost: number
  total_payout: number
  roi: number
  config_fingerprints: Record<string, number>
}

export interface PrizeLevel {
  rank: number
  name: string
  condition: string
  amount: number
  floating: boolean
  prob: number
  contribution: number
}
export interface PayoutResult {
  lottery_code: string
  lottery_name: string
  price_per_ticket: number
  official_return_rate: number
  current_prize_rate: number
  fixed_roi: number
  reference_roi: number
  expected_payout_per_ticket: number
  any_prize_prob: number
  floating_assumptions: string
  note: string
  levels: PrizeLevel[]
}
export interface CompoundOddsTier {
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
  expected_payout: number
  fixed_roi: number
  reference_roi: number
  breakeven_text: string
  approx: boolean
}
export interface CompoundOddsResult {
  lottery_code: string
  lottery_name: string
  total_combos: number
  positional: boolean
  price_rule: string
  tiers: CompoundOddsTier[]
  payout: PayoutResult
  note: string
}

export interface SimulateSummary { avg_hit: number; min_hit: number; max_hit: number }
export interface SimulateResult {
  lottery_code: string
  sims: number
  per_draw: number
  max_number: number
  theoret: number
  summary: SimulateSummary
  dist: ComboItem[]
}

export interface AuditCheck {
  key: string
  name: string
  statistic: number
  p_value: number
  adjusted_p: number
  significant: boolean
  detail: string
}
export interface AuditResult {
  lottery_code: string
  lottery_name: string
  window: string
  from: string
  to: string
  total_draws: number
  effective_from: string
  min_detectable_deviation: number
  checks: AuditCheck[]
  conclusion: string
}

export interface StateTheory {
  sum_mean: number; sum_sigma: number
  span_mean: number; span_sigma: number
  odd_mean: number; odd_sigma: number
  big_mean: number; big_sigma: number
}

export interface StatePoint {
  issue: string; date: string
  sum: number; span: number; odd: number; big: number
  sum_z: number; span_z: number; odd_z: number; big_z: number
}

export interface ScopeResult {
  lottery_code: string
  window: string
  total_draws: number
  from: string
  to: string
  latest_issue: string
  latest_date: string
  effective_from: string
}

export interface StateResult {
  lottery_code: string; window: string; limit: number
  total_draws: number; shown: number; from: string; to: string
  theory: StateTheory
  points: StatePoint[]
  current: StatePoint
  summary: {
    sum_avg: number; span_avg: number; odd_avg: number; big_avg: number
    sum_z: number; span_z: number; odd_z: number; big_z: number
    beyond_1: number; beyond_2: number; streak: number; streak_z: number
  }
}

export interface PageResult<T> { list: T[]; total: number; page: number; page_size: number }

export interface FetchLog {
  id: number
  lottery_code: string
  trigger: string
  status: 'ok' | 'error'
  fetched: number
  inserted: number
  skipped: number
  invalid: number
  latest_issue: string
  latest_date: string
  message: string
  created_at: string
}

export interface AutoStatus {
  running: boolean
  last_run_at: string
  last_error: string
  results: Record<string, { total: number; inserted: number; skipped: number; latest_issue: string; latest_date: string }>
}

export interface CommunityStrategyRow {
  id: string
  name: string
  family: string
  note: string
  round_wins: number
  rounds: number
  round_win_rate: number
  wilson_ci: [number, number]
  exact_win_prob: number
  exact_expected_wins: number
  exact_p: number
  exact_bh: number
  exact_significant: boolean
  ticket_win_rate: number
  avg_hit_per_ticket: number
  cost: number
  payout: number
  floating_payout: number
  roi: number
  normal_roi: number
  structure_gain: number
  mcnemar_vs_random_p: number
  mcnemar_bh: number
}

export interface CommunityLabResult {
  lottery_code: string
  lottery_name: string
  rounds: number
  from: string
  to: string
  pick_count: number
  lookback: number
  prize_rule: string
  strategies: CommunityStrategyRow[]
  leakage: { honest_round_win_rate: number; leaked_round_win_rate: number; inflation_pp: number; note: string }
  conclusion: string
  note: string
}

export interface DantuoStructure {
  front_dan: number
  front_tuo: number
  back_dan: number
  back_tuo: number
  tickets: number
  cost: number
  exact_round_win_prob: number
  independent_round_win_prob: number
  structure_gain: number
  jackpot_prob: number
  ticket_any_prize_prob: number
  expected_payout: number
  expected_net: number
  fixed_roi: number
  reference_roi: number
  normal_roi: number
  approximate: boolean
}

export interface DantuoLabResult {
  lottery_code: string
  lottery_name: string
  prize_rule: string
  front_pool: number[]
  back_pool: number[]
  budget: number
  max_tickets: number
  structures: DantuoStructure[]
  optimal_by_goal: Record<string, DantuoStructure>
  dan_penalty: { back_dan: number; best_structure: string; tickets: number; exact_round_win_prob: number; loss_pp: number }[]
  identity_test: { identical: boolean; description: string; variants: DantuoStructure[] }
  kelly: number
  conclusion: string
  note: string
}

export interface CoverRankProb {
  rank: number
  name: string
  floating: boolean
  prob_given_premise: number
  payout: number
}

export interface CoverExactResult {
  lottery_code: string
  pool_size: number
  k: number
  keep: number
  tickets: number
  guaranteed: boolean
  min_tickets_lower: number
  coverage: number
  draw_subsets: number
  exact_round_win_prob: number
  exact_rank_probs: CoverRankProb[]
  exact_expected_tickets: number
  expected_win_payout: number
  exact_roi: number
  exact_fixed_roi: number
  independent_roi: number
  roi_gap_pp: number
  premise_prob: number
  note: string
}

export interface CompoundDecodeRank {
  rank: number
  name: string
  floating: boolean
  prob: number
  payout: number
  contribution: number
}

export interface CompoundDecodeSplitPlan {
  key: string
  name: string
  tickets: number
  any_prize_prob: number
  expected_pay: number
  fixed_pay: number
  roi: number
  fixed_roi: number
  single_ticket_any: number
}

export interface CompoundDecodeResult {
  lottery_code: string
  pool_sizes: number[]
  pick_counts: number[]
  combos: number
  cost: number
  total_combos: number
  jackpot_prob: number
  jackpot_odds: number
  any_prize_prob: number
  rank_probs: CompoundDecodeRank[]
  expected_pay: number
  fixed_pay: number
  roi: number
  fixed_roi: number
  breakeven_text: string
  split_plans: CompoundDecodeSplitPlan[]
  approximate: boolean
  note: string
}

export interface SplitScheme {
  key: string
  name: string
  tickets: number
  distinct_main: number
  distinct_extra: number
  any_prize_prob: number
  note: string
}

export interface SplitLabResult {
  lottery_code: string
  pool_sizes: number[]
  pick_counts: number[]
  budget: number
  cost: number
  pool_combos: number
  schemes: SplitScheme[]
  best_key: string
  conclusion: string
  note: string
}

export interface ChaseStep {
  step: number
  multiplier: number
  stake: number
  cumulative_cost: number
  reach_prob: number
  hit_prob: number
  stop_prob: number
  breakeven_rank: number
  breakeven_name: string
  breakeven_amount: number
  recovery_prob: number
}

export interface ChaseLabResult {
  lottery_code: string
  lottery_name: string
  mode: string
  stake_per_step: number
  multiplier: number
  steps: number
  single_ticket_hit: number
  total_cost: number
  ruin_prob: number
  one_hit_recover_prob: number
  expected_cost: number
  expected_payout: number
  expected_net: number
  kelly: number
  step_table: ChaseStep[]
  kill_steps: { step: number; prob: number }[]
  conclusion: string
  note: string
}

export interface BettingLabResult {
  lottery_code: string
  lottery_name: string
  base_tickets: number
  multiplier: number
  max_steps: number
  rounds: number
  single_ticket_any_prob: number
  single_ticket_expected: number
  single_ticket_fixed_expect: number
  single_ticket_expected_net: number
  kelly: number
  steps: {
    step: number; multiplier: number; tickets: number; cost: number; cumulative_cost: number
    exact_win_prob: number; prob_reach: number; prob_stop_here: number; expected_payout: number; net_if_win: number
  }[]
  max_round_cost: number
  ruin_prob: number
  round_expected_cost: number
  round_expected_payout: number
  round_expected_net: number
  round_normal_net: number
  historical: { rounds: number; wins: number; max_step_used: number; peak_cost: number; max_drawdown: number; final_net: number; stop_by_limit: number }
  simulation: { paths: number; net_p05: number; net_p50: number; net_p95: number }
  dilution: {
    applicable: boolean; main_pool: number; main_pick: number; birthday_pool: number
    all_birthday_combos_share: number; observed_birthday_rate: number; observed_rounds: number
    relative_collision_mult: number; note: string
  }
  conclusion: string
  note: string
}

export const api = {
  lotteries: () => http.get<never, Lottery[]>('/lotteries'),
  draws: (params: any) => http.get<never, PageResult<Draw>>('/draws', { params }),
  recent: (code: string, limit = 10) => http.get<never, Draw[]>('/draws/recent', { params: { lottery_code: code, limit } }),
  importCSV: (code: string, file: File) => {
    const fd = new FormData()
    fd.append('lottery_code', code)
    fd.append('file', file)
    return http.post<never, any>('/draws/import', fd, { headers: { 'Content-Type': 'multipart/form-data' } })
  },
  deleteDraw: (id: number) => http.delete<never, any>(`/draws/${id}`),
  deleteBatch: (code: string) => http.delete<never, any>('/draws/batch', { params: { lottery_code: code } }),
  check: (code: string) => http.get<never, any>('/draws/check', { params: { lottery_code: code } }),
  fetchDraws: (code: string, limit = 30) => {
    const fd = new FormData()
    fd.append('lottery_code', code)
    return http.post<never, any>('/draws/fetch', fd, { params: { limit }, headers: { 'Content-Type': 'multipart/form-data' } })
  },
  sources: () => http.get<never, any[]>('/draws/sources'),
  fetchLogs: () => http.get<never, FetchLog[]>('/draws/fetch/logs'),
  autoStatus: () => http.get<never, AutoStatus>('/draws/auto/status'),
  autoUpdate: () => http.post<never, AutoStatus>('/draws/auto/update'),
  backfill: () => http.post<never, any>('/draws/auto/backfill', {}, { timeout: 300000 }),
  frequency: (params: any) => http.get<never, StatsResult>('/stats/frequency', { params }),
  omission: (params: any) => http.get<never, StatsResult>('/stats/omission', { params }),
  heat: (params: any) => http.get<never, StatsResult>('/stats/heat', { params }),
  trend: (params: any) => http.get<never, TrendResult>('/stats/trend', { params }),
  trendTime: (params: any) => http.get<never, TimeTrendResult>('/stats/trend/time', { params }),
  shape: (params: any) => http.get<never, ShapeResult>('/stats/shape', { params }),
  combo: (params: any) => http.get<never, ComboResult>('/stats/combo', { params }),
  chisq: (params: any) => http.get<never, ChiSquareResult>('/stats/chisq', { params }),
  deviation: (params: any) => http.get<never, DeviationResult>('/stats/deviation', { params }),
  rolling: (params: any) => http.get<never, RollingResult>('/stats/rolling', { params }),
  sumdist: (params: any) => http.get<never, SumDistResult>('/stats/sumdist', { params }),
  backtest: (params: any) => http.get<never, BacktestResult>('/stats/backtest', { params }),
  verify: (params: any) => http.get<never, VerifyResult>('/stats/verify', { params }),
  coverLab: (params: any) => http.get<never, CoverLabResult>('/stats/cover-lab', { params, timeout: 120000 }),
  simulate: (params: any) => http.get<never, SimulateResult>('/stats/simulate', { params }),
  audit: (params: any) => http.get<never, AuditResult>('/stats/audit', { params }),
  state: (params: any) => http.get<never, StateResult>('/stats/state', { params }),
  scope: (params: any) => http.get<never, ScopeResult>('/stats/scope', { params }),
  compoundOdds: (code: string) => http.get<never, CompoundOddsResult>('/stats/compound-odds', { params: { lottery_code: code } }),
  payout: (code: string) => http.get<never, PayoutResult>('/stats/payout', { params: { lottery_code: code } }),
  paramLab: (code: string, samples = 8) => http.get<never, ParamLabResult>('/stats/param-lab', { params: { lottery_code: code, samples } }),
  communityLab: (params: any) => http.get<never, CommunityLabResult>('/stats/community-lab', { params, timeout: 120000 }),
  coverExact: (params: any) => http.get<never, CoverExactResult>('/stats/cover-exact', { params, timeout: 120000 }),
  chaseLab: (params: any) => http.get<never, ChaseLabResult>('/stats/chase-lab', { params, timeout: 120000 }),
  compoundExact: (params: any) => http.get<never, CompoundDecodeResult>('/stats/compound-exact', { params, timeout: 120000 }),
  splitLab: (params: any) => http.get<never, SplitLabResult>('/stats/split-lab', { params, timeout: 120000 }),
  dantuoLab: (params: any) => http.get<never, DantuoLabResult>('/stats/dantuo-lab', { params, timeout: 120000 }),
  bettingLab: (params: any) => http.get<never, BettingLabResult>('/stats/betting-lab', { params, timeout: 120000 }),
  strategyConfig: () => http.get<never, { active: StrategyConfig }>('/strategy/config'),
  strategySave: (config: StrategyConfig) => http.put<never, { active: StrategyConfig }>('/strategy/config', { config }),
  ledgerSummary: (code?: string) => http.get<never, LedgerSummary>('/ledger/summary', { params: code ? { lottery_code: code } : {} }),
  ledgerEntries: (code?: string, limit = 100) => http.get<never, LedgerEntry[]>('/ledger/entries', { params: { ...(code ? { lottery_code: code } : {}), limit } }),
  ledgerFreeze: (body?: { lottery_code?: string; config?: any }) => http.post<never, any>('/ledger/freeze', body || {}),
  ledgerSettle: (code?: string) => http.post<never, any>('/ledger/settle', {}, { params: code ? { lottery_code: code } : {} }),
  exportURL: (path: string, params: any) => {
    const merged = path.startsWith('stats/') ? { window: activeWindow(), ...params } : params
    const qs = new URLSearchParams(merged as any).toString()
    return `/api/v1/${path}?${qs}`
  },
}

export default http