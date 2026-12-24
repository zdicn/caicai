<template>
  <el-container class="app-shell">
    <el-aside :width="collapsed ? '64px' : '224px'" class="sidebar">
      <div class="logo" :class="{ 'logo--collapsed': collapsed }">
        <span class="logo-ball" aria-hidden="true">
          <span class="logo-ball-num ball-num ball-num--solid ball-num--red">7</span>
          <span class="logo-ball-num ball-num ball-num--solid ball-num--amber">X</span>
        </span>
        <span v-show="!collapsed" class="logo-text">
          彩票统计
          <small>CAIPIAO STATS</small>
        </span>
      </div>
      <el-menu :default-active="$route.path" router class="menu" :collapse="collapsed">
        <el-menu-item-group :title="collapsed ? '' : '概览'">
          <el-menu-item index="/dashboard">
            <Icon name="gauge" class="menu-icon" /><template #title>总览</template>
          </el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group :title="collapsed ? '' : '号码分析'">
          <el-menu-item index="/stats/frequency">
            <Icon name="bar-chart" class="menu-icon" /><template #title>频率统计</template>
          </el-menu-item>
          <el-menu-item index="/stats/omission">
            <Icon name="clock" class="menu-icon" /><template #title>遗漏分析</template>
          </el-menu-item>
          <el-menu-item index="/stats/heat">
            <Icon name="flame" class="menu-icon" /><template #title>冷热分布</template>
          </el-menu-item>
          <el-menu-item index="/stats/trend">
            <Icon name="trend" class="menu-icon" /><template #title>走势图</template>
          </el-menu-item>
          <el-menu-item index="/stats/state">
            <Icon name="trend" class="menu-icon" /><template #title>状态走线</template>
          </el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group :title="collapsed ? '' : '形态与组合'">
          <el-menu-item index="/stats/shape">
            <Icon name="scale" class="menu-icon" /><template #title>形态统计</template>
          </el-menu-item>
          <el-menu-item index="/stats/combo">
            <Icon name="link" class="menu-icon" /><template #title>组合分析</template>
          </el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group :title="collapsed ? '' : '概率验证'">
          <el-menu-item index="/stats/audit">
            <Icon name="flask" class="menu-icon" /><template #title>随机性体检</template>
          </el-menu-item>
          <el-menu-item index="/stats/probability">
            <Icon name="flask" class="menu-icon" /><template #title>科学概率</template>
          </el-menu-item>
          <el-menu-item index="/stats/backtest">
            <Icon name="target" class="menu-icon" /><template #title>历史回测</template>
          </el-menu-item>
          <el-menu-item index="/stats/verify">
            <Icon name="target" class="menu-icon" /><template #title>留样核验</template>
          </el-menu-item>
          <el-menu-item index="/stats/community">
            <Icon name="flask" class="menu-icon" /><template #title>社区策略实验室</template>
          </el-menu-item>
          <el-menu-item index="/ledger">
            <Icon name="target" class="menu-icon" /><template #title>前瞻台账</template>
          </el-menu-item>
          <el-menu-item index="/stats/simulate">
            <Icon name="dice" class="menu-icon" /><template #title>蒙特卡洛模拟</template>
          </el-menu-item>
        </el-menu-item-group>
        <el-menu-item-group :title="collapsed ? '' : '数据源'">
          <el-menu-item index="/data">
            <Icon name="database" class="menu-icon" /><template #title>数据管理</template>
          </el-menu-item>
        </el-menu-item-group>
      </el-menu>
      <div class="sidebar-footer">
        <button class="collapse-btn" :title="collapsed ? '展开侧栏' : '折叠侧栏'" @click="collapsed = !collapsed">
          <Icon name="collapse" class="menu-icon" :style="{ transform: collapsed ? 'rotate(180deg)' : '' }" />
          <span v-show="!collapsed">折叠侧栏</span>
        </button>
      </div>
    </el-aside>
    <el-container>
      <el-header class="header">
        <div class="header-left">
          <span class="header-section">{{ isAnalysis ? '数据分析' : '数据获取' }}</span>
          <span class="header-sep">/</span>
          <span class="header-crumb">{{ $route.meta.title }}</span>
          <span class="header-sub">{{ subtitle }}</span>
        </div>
        <div class="header-right">
          <!-- 统计区间：全站统一口径 -->
          <label v-if="isAnalysis" class="window-switch" :title="windowStore.current.hint">
            <span>区间</span>
            <select v-model="winModel">
              <option v-for="o in WINDOW_OPTIONS" :key="o.value" :value="o.value">{{ o.label }}</option>
            </select>
          </label>
          <!-- 彩种切换器：全站唯一切换入口 -->
          <div
            class="lottery-switch"
            :class="{ 'is-open': switchOpen }"
            @click.stop
          >
            <button
              class="lottery-switch__trigger"
              :aria-expanded="switchOpen"
              aria-haspopup="listbox"
              @click="switchOpen = !switchOpen"
            >
              <span class="lottery-switch__spec">{{ specText(lotteryStore.current) }}</span>
              <span class="lottery-switch__name">{{ lotteryStore.current?.name || '加载中' }}</span>
              <span class="lottery-switch__code">{{ lotteryStore.currentCode }}</span>
              <Icon name="chevron-down" class="lottery-switch__caret" />
            </button>
            <div v-if="switchOpen" class="lottery-switch__panel" role="listbox">
              <button
                v-for="l in lotteryStore.lotteries"
                :key="l.code"
                class="lottery-switch__item"
                :class="{ 'is-current': l.code === lotteryStore.currentCode }"
                role="option"
                @click="pickLottery(l.code)"
              >
                <span class="lottery-switch__spec">{{ specText(l) }}</span>
                <span class="lottery-switch__name">{{ l.name }}</span>
                <span class="lottery-switch__code">{{ l.code }}</span>
                <span v-if="l.code === lotteryStore.currentCode" class="lottery-switch__check">
                  <Icon name="check" />
                </span>
              </button>
            </div>
          </div>
        </div>
      </el-header>
      <el-main class="main">
        <DataScopeBar v-if="isAnalysis || $route.path === '/dashboard'" />
        <router-view v-slot="{ Component }">
          <transition name="page" mode="out-in">
            <component :is="Component" :key="isAnalysis ? `${windowStore.window}:${lotteryStore.position}` : 'static'" />
          </transition>
        </router-view>
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { useRoute } from 'vue-router'
import { useLotteryStore } from '@/stores/lottery'
import { useStrategyStore } from '@/stores/strategy'
import { useStatsWindowStore, WINDOW_OPTIONS, type StatsWindow } from '@/stores/statsWindow'
import Icon from '@/components/Icon.vue'
import DataScopeBar from '@/components/DataScopeBar.vue'
import type { Lottery } from '@/api'

const route = useRoute()
const lotteryStore = useLotteryStore()
const strategyStore = useStrategyStore()
const windowStore = useStatsWindowStore()
const isAnalysis = computed(() => route.path.startsWith('/stats/'))
const winModel = computed({
  get: () => windowStore.window,
  set: (v: StatsWindow) => windowStore.setWindow(v),
})
const collapsed = ref(window.innerWidth < 900)
const switchOpen = ref(false)
function onResize() {
  if (window.innerWidth < 900 && !collapsed.value) collapsed.value = true
}

const subtitles: Record<string, string> = {
  dashboard: '最近 5 期开奖 · 关键统计与理论配置',
  data: '导入 / 抓取 / 回补 / 删除',
  frequency: '各号出现次数与理论期望对照',
  omission: '当前未出期数与历史最长纪录',
  heat: '相对理论频率的热 / 温 / 冷分档',
  trend: '按月 / 固定窗口聚合，对照理论基线',
  state: '真实逐期形态值 · 精确理论噪声带',
  shape: '每期奇数与大号个数的分布',
  combo: '连号、重号与跨度区间的出现期数',
  audit: '六项可证伪检验与统计功效',
  probability: '卡方、偏离度、滚动率与和值分布',
  backtest: '前 80% 训练选号，后 20% 验证命中',
  verify: '每期 5 注留样，下次开奖核验，连续 30 次',
  simulate: '均匀随机选号的命中基线',
}
const subtitle = computed(() => subtitles[route.name as string] || '')

/** 彩种规格：每期取号数 / 号码池大小，如 6/33+1/16；避免用示意球号造成误读 */
function specText(l: Lottery | null): string {
  if (!l?.balls?.length) return '-'
  return l.balls.map((s) => `${s.count}/${s.max - s.min + 1}`).join('+')
}

function pickLottery(code: string) {
  lotteryStore.setCode(code)
  switchOpen.value = false
}

function onDocClick() {
  switchOpen.value = false
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') switchOpen.value = false
}

onMounted(() => {
  lotteryStore.load()
  strategyStore.hydrate()
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKey)
  window.addEventListener('resize', onResize)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKey)
  window.removeEventListener('resize', onResize)
})
</script>

<style>
/* 页面切换过渡：上浮 + 淡入 */
.page-enter-active { transition: opacity var(--dur-base) var(--ease-out), transform var(--dur-base) var(--ease-out); }
.page-leave-active { transition: opacity var(--dur-fast) ease-out, transform var(--dur-fast) ease-out; }
.page-enter-from { opacity: 0; transform: translateY(10px); }
.page-leave-to { opacity: 0; transform: translateY(-4px); }
</style>

<style scoped>
.app-shell { height: 100vh; width: 100vw; max-width: 100vw; overflow: hidden; position: relative; z-index: 1; }

/* ---------- 侧栏（工业风：近黑底 + 发丝边框 + 琥珀激活） ---------- */
.sidebar {
  background: var(--color-sidebar);
  display: flex;
  flex-direction: column;
  border-right: 1px solid rgba(255, 255, 255, 0.06);
  transition: width var(--dur-base) var(--ease-out);
  overflow: hidden;
}
.logo {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 18px 16px 14px;
  white-space: nowrap;
}
.logo--collapsed { justify-content: center; padding: 18px 0 14px; }
.logo-ball { display: inline-flex; gap: 3px; }
.logo-ball-num { width: 22px; height: 22px; font-size: 12px; font-weight: 800; }
.logo-text {
  display: flex;
  flex-direction: column;
  font-family: var(--font-display);
  font-size: 20px;
  font-weight: 700;
  letter-spacing: 0.02em;
  color: #eaedf2;
  line-height: 1.05;
}
.logo-text small {
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 500;
  letter-spacing: 0.2em;
  color: #7d8796;
  margin-top: 3px;
}

.menu { border-right: none; flex: 1; background: transparent; overflow-y: auto; overflow-x: hidden; }
.menu:not(.el-menu--collapse) { width: 100%; }
.menu .el-menu-item {
  color: var(--color-sidebar-text);
  height: 38px;
  line-height: 38px;
  margin: 2px 8px;
  border-radius: var(--radius-sm);
  font-size: var(--fs-md);
  transition: background var(--dur-fast) ease-out, color var(--dur-fast) ease-out;
}
.menu .el-menu-item:hover { background: rgba(255, 255, 255, 0.06); color: #d5dae2; }
.menu .el-menu-item.is-active {
  background: var(--color-accent-soft);
  color: var(--color-sidebar-active);
  font-weight: 600;
}
.menu .el-menu-item.is-active::before {
  content: "";
  position: absolute;
  left: 0;
  top: 6px;
  bottom: 6px;
  width: 3px;
  border-radius: 2px;
  background: var(--color-sidebar-active);
}
.el-menu-item-group__title { color: #5b6472; font-size: var(--fs-xs); letter-spacing: 0.12em; padding-left: 16px; }

.sidebar-footer {
  border-top: 1px solid rgba(255, 255, 255, 0.06);
  padding: 8px;
}
.collapse-btn {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  padding: 8px 10px;
  border: none;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-sidebar-text);
  font-size: var(--fs-sm);
  cursor: pointer;
  transition: background var(--dur-fast) ease-out, color var(--dur-fast) ease-out;
}
.collapse-btn:hover { background: rgba(255, 255, 255, 0.06); color: #d5dae2; }

/* ---------- 顶栏（发丝边框 + 半透明） ---------- */
.header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 52px;
  padding: 0 20px;
  border-bottom: 1px solid var(--color-border);
  background: var(--color-surface);
}
.header-left { display: flex; align-items: baseline; gap: 8px; min-width: 0; }
.header-section {
  font-family: var(--font-mono);
  font-size: var(--fs-xs);
  font-weight: 600;
  letter-spacing: 0.12em;
  color: var(--color-accent);
  text-transform: uppercase;
  flex-shrink: 0;
}
.header-sep { color: var(--color-border-strong); font-size: var(--fs-md); }
.header-crumb { font-size: var(--fs-md); font-weight: 600; white-space: nowrap; }
.header-sub {
  font-size: var(--fs-sm);
  color: var(--color-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
@media (max-width: 1180px) { .header-sub { display: none; } }
@media (max-width: 768px) {
  .header { height: auto; min-height: 52px; padding: 6px 12px; flex-wrap: wrap; gap: 6px; overflow: hidden; }
  .header-left { flex: 1; min-width: 0; }
  .header-crumb { display: none; }
  .header-right { gap: 6px; flex-wrap: wrap; }
}
@media (max-width: 480px) {
  .window-switch > span { display: none; }
  .window-switch { padding: 0 4px; }
  .lottery-switch__spec, .lottery-switch__code { display: none; }
  .lottery-switch__trigger { padding: 5px 7px; gap: 4px; }
}
.header-right { display: flex; align-items: center; gap: 8px; }

.window-switch {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--fs-sm);
  color: var(--color-muted);
  padding: 0 8px;
  height: 30px;
  border: 1px solid var(--color-border);
  border-radius: var(--radius-sm);
  background: var(--color-surface);
}
.window-switch select {
  border: none;
  outline: none;
  background: transparent;
  color: var(--color-text);
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
  font-weight: 500;
  cursor: pointer;
}
.window-switch select option { background: var(--color-surface); color: var(--color-text); }

.main { background: transparent; padding: var(--space-4); position: relative; z-index: 1; }
@media (max-width: 768px) { .main { padding: var(--space-3); } }
</style>