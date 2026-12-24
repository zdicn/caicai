<template>
  <div class="page-enter">
    <!-- 数据状态条 -->
    <div v-if="statusTip" class="status-bar" :class="`status-bar--${statusTip.tone}`">
      <span class="status-bar__dot" />
      <span class="status-bar__text">{{ statusTip.text }}</span>
      <span v-if="statusTip.meta" class="status-bar__meta">{{ statusTip.meta }}</span>
    </div>

    <!-- 最近开奖（置顶：用户第一眼要看的东西） -->
    <el-card>
      <template #header>
        <div class="card-header">
          <span>
            最近开奖
            <el-text v-if="lotteryStore.current" type="info" size="small" style="margin-left: 8px">
              {{ lotteryStore.current.name }} · 最近 5 期 / 共 {{ totalDraws }} 期
            </el-text>
          </span>
          <div>
            <el-button size="small" @click="exportData">导出数据</el-button>
            <el-button size="small" type="primary" @click="$router.push('/data')">管理数据</el-button>
          </div>
        </div>
      </template>
      <el-table ref="tableRef" :data="draws" v-loading="loading" stripe @expand-change="handleRowExpand" @row-click="toggleRowExpand">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="draw-detail">
              <span>期号 {{ row.issue }}</span>
              <span>开奖日期 {{ row.draw_date }}</span>
              <span v-if="row.special">特别号 {{ row.special }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="期号" width="130">
          <template #default="{ row }">
            <span class="issue-link">
              <Icon name="chevron-right" class="expand-caret" :class="{ open: expanded.has(row.id) }" />
              {{ row.issue }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="draw_date" label="开奖日期" width="130" />
        <el-table-column label="号码">
          <template #default="{ row }">
            <BallNumber v-for="n in row.numbers.split(',')" :key="n" :value="n" variant="solid" :tone="mainTone" size="md" :pad="true" />
            <span v-if="row.special" class="special-sep" />
            <BallNumber v-if="row.special" v-for="n in row.special.split(',')" :key="'s'+n" :value="n" variant="solid" tone="blue" size="md" :pad="true" />
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !draws.length" description="暂无数据，请到「数据管理」导入或抓取" />
    </el-card>

    <!-- 关键指标卡 -->
    <el-row :gutter="16" style="margin-top: 16px" v-loading="statsLoading">
      <el-col :span="6">
        <div class="metric-card metric-card--hot">
          <div class="metric-card__label">热号 TOP{{ hotNumbers.length }}<span class="metric-card__hint-inline">（{{ windowStore.current.label }} · {{ lotteryStore.currentPositionName }}）</span></div>
          <div class="metric-card__value">
            <BallNumber v-for="b in hotNumbers" :key="b.number" :value="b.number" tone="red" size="md" :pad="true" />
            <span v-if="!hotNumbers.length" class="placeholder-dash">-</span>
          </div>
        </div>
      </el-col>
      <el-col :span="6">
        <div class="metric-card metric-card--cold">
          <div class="metric-card__label">冷号 TOP{{ coldNumbers.length }}<span class="metric-card__hint-inline">（{{ windowStore.current.label }} · {{ lotteryStore.currentPositionName }}）</span></div>
          <div class="metric-card__value">
            <BallNumber v-for="b in coldNumbers" :key="b.number" :value="b.number" tone="blue" size="md" :pad="true" />
            <span v-if="!coldNumbers.length" class="placeholder-dash">-</span>
          </div>
        </div>
      </el-col>
      <el-col :span="6">
        <div class="metric-card metric-card--omit">
          <div class="metric-card__label">最大当前遗漏<span class="metric-card__hint-inline">（{{ lotteryStore.currentPositionName }}）</span></div>
          <div class="metric-card__value">
            <template v-if="maxOmitBall">
              <BallNumber :value="maxOmitBall.number" tone="amber" size="md" :pad="true" />
              <small>{{ maxOmitBall.current_omit }} 期未出</small>
            </template>
            <span v-else class="placeholder-dash">-</span>
          </div>
          <div class="metric-card__hint">{{ maxOmitBall ? `号码 ${maxOmitBall.number} 已遗漏 ${maxOmitBall.current_omit} 期` : '计算中' }}</div>
        </div>
      </el-col>
      <el-col :span="6">
        <div class="metric-card metric-card--stat">
          <div class="metric-card__label">均匀性检验 p 值</div>
          <div class="metric-card__value">
            <span :style="{ color: pColor }">{{ pDisplay }}</span>
          </div>
          <div class="metric-card__hint">卡方拟合优度（{{ windowStore.current.label }} · {{ lotteryStore.currentPositionName }}）· p ≥ 0.05 视为与均匀一致</div>
        </div>
      </el-col>
    </el-row>

    <div class="dashboard-legend">
      <span>口径：{{ windowStore.current.label }} · {{ lotteryStore.currentPositionName }} · 热/冷＝频率相对理论值 &gt;1.2 / &lt;0.8；遗漏与 p 值同口径计算。历史统计不代表下期倾向。</span>
    </div>

    <!-- 选号推荐（复式 / 单式，按当前彩种统计特征生成） -->
    <el-card style="margin-top: 16px" v-loading="recLoading">
      <template #header>
        <div class="card-header">
          <span>
            选号推荐
            <el-text v-if="lotteryStore.current" type="info" size="small" style="margin-left: 8px">
              {{ STRATEGY_LABELS[strategyStore.config.strategy] }} · {{ strategyStore.config.pick_count }} 注单式 + 小复式 / 大复式 · 每期独立随机
            </el-text>
          </span>
          <div class="rec-actions">
            <el-radio-group v-model="recStrategy" size="small" @change="genRecommend">
              <el-radio-button v-for="s in strategies" :key="s.value" :value="s.value">
                {{ s.label }}
              </el-radio-button>
            </el-radio-group>
            <el-button size="small" @click="genRecommend(true)">换一组</el-button>
          </div>
        </div>
      </template>

      <template v-if="rec">
        <!-- 理论科学配置：5 注单式 + 3 种复式（选号型）/ 5 注直选 + 定位胆（位选型） -->
        <div class="rec-block">
          <div class="rec-block__head">
            <span class="rec-title">单式推荐</span>
            <el-tag size="small" type="primary" effect="plain">{{ rec.singles.length }} 注 · ¥{{ rec.singles.length * 2 }}</el-tag>
            <el-text type="info" size="small">{{ STRATEGY_META[recStrategy].label }}</el-text>
          </div>
          <div class="rec-single-list">
            <div v-for="(s, i) in rec.singles" :key="i" class="rec-single-row">
              <span class="rec-single-idx">{{ i + 1 }}</span>
              <div class="rec-balls">
                <template v-for="(grp, gi) in s.groups" :key="gi">
                  <span v-if="gi > 0" class="rec-group-sep" />
                  <BallNumber
                    v-for="n in grp"
                    :key="`${gi}-${n}`"
                    :value="n"
                    :tone="groupTone(gi)"
                    variant="soft"
                    size="md"
                    :pad="true"
                  />
                </template>
              </div>
              <span class="rec-single-sum">{{ singleShape(s) }}</span>
            </div>
          </div>
        </div>

        <!-- 位选型：定位胆 -->
        <div v-if="rec.positionDan" class="rec-block rec-block--bordered">
          <div class="rec-block__head"><span class="rec-title">定位胆（直选参考）</span></div>
          <div class="rec-pos-grid">
            <div v-for="(p, i) in rec.positionDan" :key="i" class="rec-pos-item">
              <span class="rec-pos-item__name">{{ p.name }}</span>
              <BallNumber :value="p.numbers[0]" :tone="mainTone" variant="soft" size="md" :pad="true" />
            </div>
          </div>
        </div>

        <!-- 位选型：小/大定位复式 -->
        <div v-if="rec.positionCompounds?.length" class="rec-block rec-block--bordered">
          <div class="rec-block__head">
            <span class="rec-title">定位复式（小 / 大）</span>
            <el-text type="info" size="small">每位多选 → 覆盖更多直选组合</el-text>
          </div>
          <div class="rec-compound-list">
            <div v-for="(pc, i) in rec.positionCompounds" :key="pc.key" class="rec-compound-row">
              <div class="rec-compound-head">
                <span class="rec-compound-label">{{ pc.label }}</span>
                <el-tag size="small" :type="i === 0 ? 'success' : 'warning'" effect="plain">
                  {{ pc.combos }} 注 · ¥{{ ticketCost(pc.combos) }}
                </el-tag>
                <span v-if="pc.odds" class="rec-odds-inline">
                  直选概率 {{ (pc.odds.jackpot_prob * 100).toFixed(2) }}%（1/{{ Math.round(pc.odds.jackpot_odds) }}）· 单注 {{ (pc.odds.single_jackpot_prob * 100).toFixed(3) }}%
                </span>
              </div>
              <div class="rec-balls">
                <template v-for="(grp, gi) in pc.groups" :key="gi">
                  <span v-if="gi > 0" class="rec-group-sep" />
                  <BallNumber
                    v-for="n in grp"
                    :key="`pc${i}-${gi}-${n}`"
                    :value="n"
                    :tone="groupTone(gi)"
                    variant="soft"
                    size="md"
                    :pad="true"
                  />
                </template>
              </div>
              <div class="rec-meta">每位 {{ pc.groups.map((g) => g.length).join('/') }} 码直选，奇偶尽量均衡；{{ pc.combos }} 注 × 2 元</div>
            </div>
          </div>
        </div>

        <!-- 选号型：小复式 / 大复式（含精确概率） -->
        <div v-if="rec.compounds.length" class="rec-block rec-block--bordered">
          <div class="rec-block__head">
            <span class="rec-title">复式推荐 · 小复式 / 大复式</span>
            <el-text type="info" size="small">覆盖更多组合 → 提高期级中奖率，成本同步增加</el-text>
          </div>
          <div class="rec-compound-list">
            <div v-for="(cp, i) in rec.compounds" :key="cp.key" class="rec-compound-row">
              <div class="rec-compound-head">
                <span class="rec-compound-label">{{ cp.label }}</span>
                <el-tag size="small" :type="i === 0 ? 'success' : 'warning'" effect="plain">
                  {{ cp.combos }} 注 · ¥{{ ticketCost(cp.combos) }}
                </el-tag>
                <span v-if="cp.odds" class="rec-odds-inline">
                  覆盖单注 {{ cp.combos }} 倍
                </span>
              </div>
              <div class="rec-balls">
                <BallNumber v-for="n in cp.numbers" :key="n" :value="n" :tone="mainTone" variant="soft" size="md" :pad="true" />
                <template v-for="(grp, gi) in cp.extra" :key="gi">
                  <span class="rec-group-sep" />
                  <BallNumber
                    v-for="n in grp"
                    :key="`e${i}-${gi}-${n}`"
                    :value="n"
                    :tone="groupTone(gi + 1)"
                    variant="soft"
                    size="md"
                    :pad="true"
                  />
                </template>
              </div>
              <div v-if="cp.odds" class="rec-odds-grid">
                <div class="rec-odds-cell">
                  <span class="rec-odds-cell__label">本期至少中一注</span>
                  <span class="rec-odds-cell__val">{{ (cp.odds.any_prize_prob * 100).toFixed(2) }}%</span>
                  <span class="rec-odds-cell__sub">单注 {{ (cp.odds.single_any_prize_prob * 100).toFixed(2) }}% · ×{{ cp.odds.lift.toFixed(1) }}</span>
                </div>
                <div class="rec-odds-cell">
                  <span class="rec-odds-cell__label">本期中头奖</span>
                  <span class="rec-odds-cell__val">1 / {{ Math.round(cp.odds.jackpot_odds).toLocaleString() }}</span>
                  <span class="rec-odds-cell__sub">单注 1 / {{ Math.round(1 / cp.odds.single_jackpot_prob).toLocaleString() }}</span>
                </div>
                <div class="rec-odds-cell">
                  <span class="rec-odds-cell__label">成本 / 期望奖金</span>
                  <span class="rec-odds-cell__val">¥{{ cp.odds.cost }}</span>
                  <span class="rec-odds-cell__sub">期望 ¥{{ cp.odds.expected_payout.toFixed(2) }} · {{ cp.odds.expected_win_tickets.toFixed(2) }} 注中奖</span>
                </div>
                <div class="rec-odds-cell">
                  <span class="rec-odds-cell__label">理论回报率（ROI）</span>
                  <span class="rec-odds-cell__val">{{ (cp.odds.reference_roi * 100).toFixed(1) }}%</span>
                  <span class="rec-odds-cell__sub">固定奖 {{ (cp.odds.fixed_roi * 100).toFixed(1) }}% · 官方计提 {{ ((compoundOdds?.payout?.official_return_rate ?? 0) * 100).toFixed(0) }}%</span>
                </div>
              </div>
              <div class="rec-meta">
                主选 {{ cp.numbers.length }} 码中取 {{ cp.pick }} 码<template v-if="cp.extra.length">，副球位各取 {{ cp.extraPicks.join('/') }} 码</template>，合计 {{ cp.combos }} 注<template v-if="cp.odds?.breakeven_text"> · {{ cp.odds.breakeven_text }}</template>{{ cp.odds?.approx ? '（特别号与主号同池不放回，任意奖级概率为独立近似）' : '' }}
              </div>
            </div>
          </div>
        </div>

        <!-- 策略参数面板：调整后只重新生成组号，不触碰统计/奖级/缓存口径 -->
        <el-collapse v-model="paramPanels" class="strategy-panel">
          <el-collapse-item name="params">
            <template #title>
              <span>策略参数设置 · {{ STRATEGY_LABELS[strategyStore.config.strategy] }} / {{ strategyStore.config.pick_count }} 注</span>
              <el-text type="info" size="small" style="margin-left: 10px">随时调整，仅影响推荐与留样核验；官方奖级、赔率、统计口径不变</el-text>
            </template>
            <div class="strategy-presets">
              <span class="strategy-presets__label">快速预设</span>
              <el-button
                v-for="p in STRATEGY_PRESETS"
                :key="p.key"
                size="small"
                :type="strategyStore.activePreset === p.key ? 'primary' : 'default'"
                :title="p.desc"
                @click="strategyStore.applyPreset(p.key)"
              >{{ p.name }}</el-button>
              <el-button size="small" text @click="strategyStore.reset()">恢复默认</el-button>
            </div>
            <div class="strategy-legend">
              <span class="strategy-legend__item"><i class="eff-dot eff-dot--structural" />结构杠杆</span>
              <span class="strategy-legend__item"><i class="eff-dot eff-dot--path" />路径型（极差&lt;0.02pp）</span>
              <span class="strategy-legend__item"><i class="eff-dot eff-dot--sampling" />抽样/性能</span>
              <span class="strategy-legend__hint">标记来自 <code>/stats/param-lab</code> 精确扫参实证；hover 看说明</span>
            </div>
            <div v-for="g in paramGroups" :key="g.name" class="strategy-group">
              <div class="strategy-group__title">{{ g.name }}</div>
              <div class="strategy-grid">
                <div
                  v-for="f in g.fields"
                  :key="f.key"
                  class="strategy-field"
                  :class="[`strategy-field--${f.effect || 'path'}`, { 'strategy-field--changed': isChanged(f.key) }]"
                >
                  <div class="strategy-field__head">
                    <span>{{ f.label }}</span>
                    <span class="strategy-field__val">{{ formatParam(f, strategyStore.config[f.key]) }}</span>
                  </div>
                  <div class="strategy-field__meta">
                    <el-tooltip :content="EFFECT_META[f.effect || 'path'].desc" placement="top" :show-after="300">
                      <el-tag size="small" :type="EFFECT_META[f.effect || 'path'].type" effect="plain">{{ EFFECT_META[f.effect || 'path'].label }}</el-tag>
                    </el-tooltip>
                    <span class="strategy-field__range" v-if="f.min !== undefined && f.max !== undefined">{{ f.min }}~{{ f.max }}</span>
                  </div>
                  <el-select
                    v-if="f.type === 'enum'"
                    :model-value="strategyStore.config[f.key]"
                    size="small"
                    style="width: 100%"
                    @update:model-value="(v: any) => setParam(f.key, v)"
                  >
                    <el-option v-for="o in f.options" :key="o" :value="o" :label="STRATEGY_LABELS[o as StrategyKind]" />
                  </el-select>
                  <el-switch
                    v-else-if="f.type === 'bool'"
                    :model-value="Boolean(strategyStore.config[f.key])"
                    active-text="已开启"
                    inactive-text="关闭"
                    @update:model-value="(v: any) => setParam(f.key, v)"
                  />
                  <div v-else class="strategy-number">
                    <el-input-number
                      :model-value="Number(strategyStore.config[f.key])"
                      :min="f.min"
                      :max="f.max"
                      :step="f.step"
                      size="small"
                      controls-position="right"
                      style="width: 100%"
                      @update:model-value="(v: any) => setParam(f.key, v)"
                    />
                    <el-slider
                      :model-value="Number(strategyStore.config[f.key])"
                      :min="f.min"
                      :max="f.max"
                      :step="f.step"
                      size="small"
                      :show-tooltip="false"
                      @update:model-value="(v: any) => setParam(f.key, v)"
                    />
                  </div>
                  <div class="strategy-field__desc">{{ f.desc }}</div>
                  <div class="strategy-field__foot">
                    <span class="strategy-field__default">默认 {{ formatParam(f, DEFAULT_STRATEGY_CONFIG[f.key]) }}</span>
                    <el-button v-if="isChanged(f.key)" size="small" text type="primary" @click="resetField(f.key)">恢复</el-button>
                  </div>
                </div>
              </div>
            </div>
          </el-collapse-item>
        </el-collapse>

        <div v-if="rec.oddsNote" class="rec-theory-note">{{ rec.oddsNote }}</div>

        <!-- 官方奖级奖金与回报率口径 -->
        <el-collapse v-if="compoundOdds?.payout" class="payout-collapse">
          <el-collapse-item name="payout">
            <template #title>
              <span>成本与回报率明细 · 官方奖级奖金表</span>
              <el-text type="info" size="small" style="margin-left: 10px">
                {{ TICKET_PRICE }} 元/注 · 固定奖回报率 {{ (compoundOdds.payout.fixed_roi * 100).toFixed(1) }}% · 含浮动参考 {{ (compoundOdds.payout.reference_roi * 100).toFixed(1) }}% · 官方奖金计提 {{ (compoundOdds.payout.official_return_rate * 100).toFixed(0) }}%
              </el-text>
            </template>
            <el-table :data="compoundOdds.payout.levels" size="small">
              <el-table-column prop="name" label="奖级" width="90" />
              <el-table-column prop="condition" label="中奖条件" min-width="160" />
              <el-table-column label="单注奖金" width="130" align="right">
                <template #default="{ row }">
                  ¥{{ row.amount.toLocaleString() }}<el-text v-if="row.floating" type="warning" size="small"> 参考</el-text>
                </template>
              </el-table-column>
              <el-table-column label="单注概率" width="120" align="right">
                <template #default="{ row }">1 / {{ Math.round(1 / Math.max(row.prob, 1e-12)).toLocaleString() }}</template>
              </el-table-column>
              <el-table-column label="每 2 元回报贡献" width="140" align="right">
                <template #default="{ row }">{{ (row.contribution * 100).toFixed(3) }}%</template>
              </el-table-column>
            </el-table>
            <div class="rec-theory-note">{{ compoundOdds.payout.floating_assumptions }}</div>
            <div class="rec-theory-note">{{ compoundOdds.payout.note }}</div>
          </el-collapse-item>
        </el-collapse>

        <div class="rec-foot">
          <span class="rec-note">{{ rec.note }}</span>
          <el-button size="small" text type="primary" @click="copyRecommend">复制方案</el-button>
        </div>
      </template>
      <el-empty v-else-if="!recLoading" description="暂无统计数据，无法生成推荐" :image-size="60" />
    </el-card>

    <!-- 快捷分析入口（当前彩种专属） -->
    <el-row :gutter="16" style="margin-top: 16px">
      <el-col :span="24">
        <el-card>
          <template #header><span>快捷分析</span></template>
          <div class="quick-grid">
            <div v-for="q in quickLinks" :key="q.path" class="quick-card" @click="$router.push(q.path)">
              <span class="quick-card__icon"><Icon :name="q.icon" /></span>
              <div class="quick-card__body">
                <div class="quick-card__title">{{ q.title }}</div>
                <div class="quick-card__desc">{{ q.desc }}</div>
              </div>
              <span class="quick-card__arrow"><Icon name="chevron-right" /></span>
            </div>
          </div>
        </el-card>
      </el-col>
    </el-row>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api, type Draw, type StatsResult, type ChiSquareResult, type CompoundOddsResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import { useStatsWindowStore } from '@/stores/statsWindow'
import BallNumber from '@/components/BallNumber.vue'
import Icon from '@/components/Icon.vue'
import { PALETTE } from '@/utils/chartPalette'
import { TICKET_PRICE, ticketCost } from '@/domain/lottery'
import {
  recommend,
  newSeed,
  STRATEGY_META,
  type BallStatLike,
  type RecommendStrategy,
  type RecommendResult,
} from '@/utils/recommend'
import {
  DEFAULT_STRATEGY_CONFIG,
  EFFECT_META,
  STRATEGY_FIELDS,
  STRATEGY_LABELS,
  STRATEGY_PRESETS,
  type StrategyConfig,
  type StrategyField,
  type StrategyKind,
} from '@/domain/strategy'
import { useStrategyStore } from '@/stores/strategy'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const windowStore = useStatsWindowStore()
const strategyStore = useStrategyStore()

const draws = ref<Draw[]>([])
const totalDraws = ref(0)
const loading = ref(false)
const statsLoading = ref(false)
const expanded = ref(new Set<number>())

const freq = ref<StatsResult | null>(null)
const allStats = ref<(StatsResult | null)[]>([])
const activeStats = computed(() => allStats.value[lotteryStore.position] || freq.value)
const statsByPosition = ref<BallStatLike[][]>([])
const chisq = ref<ChiSquareResult | null>(null)
const compoundOdds = ref<CompoundOddsResult | null>(null)
const autoStatus = ref<any>(null)

const code = computed(() => lotteryStore.currentCode)

const mainTone = computed<'red' | 'blue'>(() => {
  const spec = lotteryStore.current?.balls?.[0]
  return spec && /蓝|后区|特别/.test(spec.name) ? 'blue' : 'red'
})
/** 副球位用蓝色系区分（蓝球/后区/特别号） */
function groupTone(gi: number): 'red' | 'blue' {
  const spec = lotteryStore.current?.balls?.[gi]
  return spec && /蓝|后区|特别/.test(spec.name) ? 'blue' : mainTone.value
}
/** 彩民习惯核对：和值 / 跨度 / 奇偶比 / 大小比（选号型取主球位，位选型取全部位数） */
function singleShape(s: { groups: number[][] }): string {
  const head = lotteryStore.current?.balls?.[0]
  const nums = head && head.count > 1 ? s.groups[0] : s.groups.flat()
  if (!nums.length) return ''
  const sum = nums.reduce((a, b) => a + b, 0)
  const sorted = [...nums].sort((a, b) => a - b)
  const span = sorted[sorted.length - 1] - sorted[0]
  const odd = nums.filter((n) => n % 2 === 1).length
  const mid = head ? Math.floor((head.min + head.max) / 2) : 0
  const big = nums.filter((n) => n > mid).length
  return `和值 ${sum} · 跨度 ${span} · 奇偶 ${odd}:${nums.length - odd} · 大小 ${big}:${nums.length - big}`
}

const hotNumbers = computed(() =>
  [...(activeStats.value?.balls || [])].sort((a, b) => b.count - a.count).slice(0, 3)
)
const coldNumbers = computed(() =>
  [...(activeStats.value?.balls || [])].sort((a, b) => a.count - b.count).slice(0, 3)
)
const maxOmitBall = computed(() => {
  const balls = activeStats.value?.balls || []
  if (!balls.length) return null
  return balls.reduce((m, b) => (b.current_omit > m.current_omit ? b : m), balls[0])
})
const pDisplay = computed(() => {
  if (!chisq.value) return '-'
  const p = chisq.value.p_value
  if (p === undefined || p === null) return '-'
  return p < 0.001 ? '<0.001' : p.toFixed(3)
})
const pColor = computed(() => {
  const p = chisq.value?.p_value
  if (p === undefined || p === null) return 'var(--color-muted)'
  return p < 0.05 ? PALETTE.red : PALETTE.green
})

/** 最近一期期号（状态条回退展示用） */
const latestIssue = computed(() => draws.value[0]?.issue || '-')

const statusTip = computed<{ tone: 'ok' | 'warn' | 'err' | 'info'; text: string; meta?: string } | null>(() => {
  const st = autoStatus.value
  if (!st) return null
  if (st.running) return { tone: 'info', text: '自动更新进行中…' }
  const r = st.results[code.value]
  if (r) {
    if (st.last_error && st.last_error.startsWith(code.value)) {
      return { tone: 'err', text: `最近抓取失败：${st.last_error}` }
    }
    return {
      tone: 'ok',
      text: `数据已同步：最新第 ${r.latest_issue} 期（${r.latest_date}）`,
      meta: `共 ${totalDraws.value} 期入库`,
    }
  }
  // 本次会话无抓取记录（如服务重启后内存态为空）：有数据即视为可用
  if (totalDraws.value > 0) {
    return {
      tone: 'ok',
      text: `本地数据 ${totalDraws.value} 期，最新第 ${latestIssue.value} 期`,
      meta: '自动更新状态见「数据管理」',
    }
  }
  return { tone: 'warn', text: '当前彩种暂无数据，可到「数据管理」手动抓取或导入' }
})

// 行内展开图标与 el-table 展开行状态联动（点击行也可展开）
const tableRef = ref<any>()
function handleRowExpand(row: Draw, rows: Draw[]) {
  const s = new Set(expanded.value)
  if (rows.includes(row)) s.add(row.id)
  else s.delete(row.id)
  expanded.value = s
}
function toggleRowExpand(row: Draw) {
  tableRef.value?.toggleRowExpansion(row)
}

const quickLinks = [
  { path: '/stats/frequency', icon: 'bar-chart' as const, title: '频率统计', desc: '号码出现次数与频率分布' },
  { path: '/stats/omission', icon: 'clock' as const, title: '遗漏分析', desc: '当前与历史遗漏追踪' },
  { path: '/stats/trend', icon: 'trend' as const, title: '走势图', desc: '范围与固定期数窗口 · 理论基线对照' },
  { path: '/stats/state', icon: 'trend' as const, title: '状态走线', desc: '真实逐期走线 · 噪声带与当前状态读数' },
  { path: '/stats/audit', icon: 'flask' as const, title: '随机性体检', desc: '六项可证伪检验与统计功效' },
  { path: '/stats/probability', icon: 'flask' as const, title: '科学概率', desc: '卡方检验与偏离度分析' },
  { path: '/stats/heat', icon: 'flame' as const, title: '冷热分布', desc: '冷热分档与观测比' },
]

/* ---------- 选号推荐（复式/单式） ---------- */

const strategies = (Object.keys(STRATEGY_META) as RecommendStrategy[]).map((v) => ({
  value: v,
  label: STRATEGY_META[v].label,
}))
const recStrategy = computed<RecommendStrategy>({
  get: () => strategyStore.config.strategy,
  set: (v) => strategyStore.setStrategy(v),
})
const rec = ref<RecommendResult | null>(null)
const recLoading = ref(false)
const paramPanels = ref<string[]>([])
let recSeed = newSeed()

const paramGroups = computed(() => {
  const groups: { name: string; fields: StrategyField[] }[] = []
  for (const f of STRATEGY_FIELDS) {
    let g = groups.find((x) => x.name === f.group)
    if (!g) {
      g = { name: f.group, fields: [] }
      groups.push(g)
    }
    g.fields.push(f)
  }
  return groups
})
function formatParam(f: StrategyField, v: StrategyConfig[keyof StrategyConfig]): string {
  if (f.type === 'enum') return STRATEGY_LABELS[v as StrategyKind]
  if (f.type === 'bool') return v ? '开启' : '关闭'
  if (f.type === 'int') return String(v)
  return Number(v).toFixed(2).replace(/0+$/, '').replace(/\.$/, '')
}
function setParam(key: keyof StrategyConfig, value: unknown) {
  ;(strategyStore.setField as (k: keyof StrategyConfig, v: unknown) => void)(key, value)
}
function isChanged(key: keyof StrategyConfig) {
  return strategyStore.config[key] !== DEFAULT_STRATEGY_CONFIG[key]
}
function resetField(key: keyof StrategyConfig) {
  setParam(key, DEFAULT_STRATEGY_CONFIG[key])
}

function genRecommend(fresh = false) {
  if (fresh) recSeed = newSeed()
  const balls = lotteryStore.current?.balls
  if (!balls || !balls.length || !statsByPosition.value[0]?.length) {
    rec.value = null
    return
  }
  recLoading.value = true
  try {
    rec.value = recommend(
      lotteryStore.current!.name,
      balls,
      statsByPosition.value,
      recStrategy.value,
      recSeed,
      compoundOdds.value,
      strategyStore.config
    )
  } finally {
    recLoading.value = false
  }
}

function copyRecommend() {
  if (!rec.value || !lotteryStore.current) return
  const lines: string[] = [`${lotteryStore.current.name} 选号推荐（理论科学配置）`]
  rec.value.singles.forEach((s, i) => lines.push(`单式${i + 1} ${s.groups.map((g) => g.join(' ')).join(' | ')}`))
  for (const cp of rec.value.compounds) {
    const groups = [cp.numbers, ...cp.extra].map((g) => g.join(' ')).join(' | ')
    const odds = cp.odds
      ? ` · 本期至少中一注 ${(cp.odds.any_prize_prob * 100).toFixed(2)}% · 头奖 1/${Math.round(cp.odds.jackpot_odds)} · 期望奖金 ¥${cp.odds.expected_payout.toFixed(2)} · 回报率 ${(cp.odds.reference_roi * 100).toFixed(1)}%（固定奖 ${(cp.odds.fixed_roi * 100).toFixed(1)}%）`
      : ''
    lines.push(`${cp.label} ${groups}（${cp.combos} 注 · ¥${ticketCost(cp.combos)}${odds}）`)
  }
  if (rec.value.positionDan) {
    lines.push(`定位胆 ${rec.value.positionDan.map((p) => p.numbers[0]).join(' ')}`)
  }
  for (const pc of rec.value.positionCompounds || []) {
    lines.push(`${pc.label} ${pc.groups.map((g) => g.join(' ')).join(' | ')}（${pc.combos} 注 · 直选概率 ${(pc.odds?.jackpot_prob ?? 0).toFixed(3)}）`)
  }
  navigator.clipboard?.writeText(lines.join('\n')).then(
    () => ElMessage.success('方案已复制到剪贴板'),
    () => ElMessage.warning('复制失败，请手动选择')
  )
}

// 切彩种：先清旧数据避免错配，再由最新请求一次性回填
watch(code, () => {
  freq.value = null
  allStats.value = []
  statsByPosition.value = []
  chisq.value = null
  compoundOdds.value = null
  autoStatus.value = null
  draws.value = []
  totalDraws.value = 0
  rec.value = null
  load()
})
watch([code, statsByPosition, compoundOdds, () => strategyStore.config], () => genRecommend())
watch(() => lotteryStore.position, () => load())

let loadSeq = 0
async function load() {
  const seq = ++loadSeq
  loading.value = true
  statsLoading.value = true
  try {
    if (!lotteryStore.current) await lotteryStore.load()
    const cur = code.value
    const ballCount = lotteryStore.current?.balls?.length || 1
    const [recent, page, mainStats, extraStats, c, st, odds] = await Promise.all([
      api.recent(cur, 5),
      api.draws({ lottery_code: cur, page_size: 1 }),
      statsCache
        .fetch<StatsResult>('frequency', { lottery_code: cur, position: 0 }, api.frequency)
        .catch(() => null),
      Promise.all(
        Array.from({ length: Math.max(0, ballCount - 1) }, (_, i) =>
          statsCache
            .fetch<StatsResult>('frequency', { lottery_code: cur, position: i + 1 }, api.frequency)
            .catch(() => null)
        )
      ),
      api.chisq({ lottery_code: cur, position: lotteryStore.position }).catch(() => null),
      api.autoStatus().catch(() => null),
      api.compoundOdds(cur).catch(() => null),
    ])
    if (seq !== loadSeq) return // 已有更新的彩种请求，丢弃过期响应
    draws.value = recent
    totalDraws.value = page.total
    freq.value = mainStats
    allStats.value = [mainStats, ...extraStats]
    statsByPosition.value = allStats.value.map((s, i) => (s?.balls || []) as BallStatLike[])
    while (statsByPosition.value.length < ballCount) statsByPosition.value.push([])
    chisq.value = c
    compoundOdds.value = odds
    autoStatus.value = st
  } finally {
    if (seq === loadSeq) {
      loading.value = false
      statsLoading.value = false
    }
  }
}

function exportData() {
  window.open(api.exportURL('draws/export', { lottery_code: code.value, format: 'csv' }), '_blank')
}

onMounted(async () => {
  await lotteryStore.load()
  load()
})
</script>

<style scoped>
.card-header { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; }

.issue-link {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  font-variant-numeric: tabular-nums;
}
.issue-link:hover { color: var(--color-accent); }
.expand-caret { display: inline-flex; transition: transform var(--dur-fast) ease-out; color: var(--color-muted); }
.expand-caret.open { transform: rotate(90deg); }
.draw-detail {
  display: flex;
  gap: 24px;
  padding: 4px 48px;
  font-size: var(--fs-sm);
  color: var(--color-muted);
  font-variant-numeric: tabular-nums;
}
.special-sep { display: inline-block; width: 12px; }
:deep(.ball-num + .ball-num) { margin-left: 5px; }
/* 隐藏 Element 默认展开箭头，保留自定义行首箭头，避免双箭头 */
:deep(.el-table__expand-icon) { display: none; }

.metric-card__hint-inline { font-size: var(--fs-xs); color: var(--color-muted); font-weight: 400; }
.metric-card__value { gap: 5px; }

/* 选号推荐 */
.rec-actions { display: inline-flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.rec-block { padding: 4px 0 10px; }
.rec-block--bordered { border-top: 1px dashed var(--el-border-color-light); padding-top: 12px; }
.rec-block__head { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; flex-wrap: wrap; }
.rec-title { font-size: var(--fs-sm); font-weight: 600; }
.rec-balls { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.rec-group-sep { display: inline-block; width: 1px; height: 16px; background: var(--el-border-color); margin: 0 4px; }
.rec-meta { margin-top: 8px; font-size: var(--fs-xs); color: var(--color-muted); }
.rec-single-list { display: flex; flex-direction: column; gap: 8px; }
.rec-single-row { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 10px; }
.rec-single-idx {
  width: 18px;
  text-align: center;
  font-size: var(--fs-xs);
  color: var(--color-muted);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}
.rec-single-sum {
  margin-left: auto;
  font-size: var(--fs-xs);
  color: var(--color-muted);
  font-variant-numeric: tabular-nums;
  flex-shrink: 0;
}
.rec-compound-list { display: flex; flex-direction: column; gap: 12px; }
.rec-compound-row { padding: 8px 10px; background: var(--el-fill-color-light); border-radius: 8px; }
.rec-compound-head { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
.rec-compound-label { font-size: var(--fs-sm); font-weight: 600; }
.rec-odds-inline { font-size: var(--fs-xs); color: var(--color-muted); font-variant-numeric: tabular-nums; }
.rec-odds-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  margin-top: 10px;
}
.payout-collapse { margin-top: 12px; }
.strategy-panel { margin-top: 12px; }
.strategy-panel :deep(.el-collapse-item__header) { font-size: var(--fs-sm); font-weight: 600; flex-wrap: wrap; height: auto; min-height: 40px; padding: 6px 0; }
.strategy-presets { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-bottom: 12px; }
.strategy-presets__label { font-size: var(--fs-xs); color: var(--color-muted); margin-right: 4px; }
.strategy-group { margin-top: 10px; }
.strategy-group__title { font-size: var(--fs-xs); font-weight: 600; color: var(--color-muted); margin-bottom: 6px; letter-spacing: .04em; }
.strategy-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 10px; }
.strategy-field { padding: 8px 10px; border: 1px solid var(--el-border-color-lighter); border-radius: 6px; background: var(--el-fill-color-light); }
.strategy-field__head { display: flex; justify-content: space-between; align-items: center; gap: 6px; font-size: var(--fs-xs); font-weight: 600; }
.strategy-field__val { font-variant-numeric: tabular-nums; color: var(--color-accent); }
.strategy-field__desc { margin-top: 4px; font-size: var(--fs-xs); color: var(--color-muted); line-height: 1.45; }
.strategy-field__meta { display: flex; align-items: center; justify-content: space-between; gap: 6px; margin: 5px 0; }
.strategy-field__range { font-size: var(--fs-xs); color: var(--color-muted); font-variant-numeric: tabular-nums; }
.strategy-field__foot { display: flex; align-items: center; justify-content: space-between; margin-top: 6px; }
.strategy-field__default { font-size: var(--fs-xs); color: var(--color-muted); }
.strategy-field--structural { border-color: var(--color-success, #529b2e); border-left: 3px solid var(--color-success, #529b2e); }
.strategy-field--path { border-left: 3px solid var(--el-border-color); }
.strategy-field--sampling { border-left: 3px solid var(--color-warning, #b88230); }
.strategy-field--changed { background: var(--el-color-primary-light-9); }
.strategy-number { display: flex; flex-direction: column; gap: 2px; }
.strategy-number :deep(.el-slider) { padding: 0 4px; }
.strategy-legend { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; margin-bottom: 10px; font-size: var(--fs-xs); color: var(--color-muted); }
.strategy-legend__item { display: inline-flex; align-items: center; gap: 4px; }
.strategy-legend__hint { margin-left: auto; font-size: var(--fs-xs); }
.eff-dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; }
.eff-dot--structural { background: var(--color-success, #529b2e); }
.eff-dot--path { background: var(--el-border-color); }
.eff-dot--sampling { background: var(--color-warning, #b88230); }
@media (max-width: 1100px) { .strategy-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 640px) { .strategy-grid { grid-template-columns: 1fr; } }
.payout-collapse :deep(.el-collapse-item__header) { font-size: var(--fs-sm); font-weight: 600; }
.rec-odds-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
  background: var(--el-bg-color);
}
.rec-odds-cell__label { font-size: var(--fs-xs); color: var(--color-muted); }
.rec-odds-cell__val {
  font-size: var(--fs-md);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--color-accent);
}
.rec-odds-cell__sub { font-size: var(--fs-xs); color: var(--color-muted); font-variant-numeric: tabular-nums; }
.rec-theory-note {
  margin-top: 10px;
  padding: 8px 12px;
  border-left: 2px solid var(--color-accent);
  background: var(--el-fill-color-light);
  border-radius: 4px;
  font-size: var(--fs-xs);
  color: var(--color-muted);
  line-height: 1.6;
}
@media (max-width: 900px) {
  .rec-odds-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 640px) {
  .rec-odds-grid { grid-template-columns: 1fr; }
  .rec-single-sum { margin-left: 0; }
}
.rec-pos-grid { display: flex; gap: 20px; flex-wrap: wrap; }
.rec-pos-item { display: flex; align-items: center; gap: 8px; }
.rec-pos-item__name { font-size: var(--fs-sm); color: var(--color-muted); }
.rec-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 4px;
  padding-top: 10px;
  border-top: 1px solid var(--el-border-color-lighter);
}
.rec-note { font-size: var(--fs-xs); color: var(--color-muted); }
.dashboard-legend {
  margin-top: 10px;
  padding: 8px 12px;
  border: 1px dashed var(--color-border);
  border-radius: var(--radius-sm);
  font-size: var(--fs-xs);
  color: var(--color-muted);
  line-height: 1.6;
}
</style>