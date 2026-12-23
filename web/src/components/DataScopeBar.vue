<template>
  <div class="scope-bar" v-if="data">
    <span class="scope-bar__lead">DATA SCOPE</span>
    <span class="scope-bar__item">口径 <b>{{ windowStore.current.label }}</b></span>
    <div v-if="canSwitchPosition && lotteryStore.positionOptions.length > 1" class="scope-bar__pos" role="group" aria-label="统计球位">
      <span class="scope-bar__pos-label">球位</span>
      <button
        v-for="o in lotteryStore.positionOptions"
        :key="o.value"
        class="scope-bar__pos-btn"
        :class="{ 'is-active': lotteryStore.position === o.value }"
        :title="`每期取 ${o.name}`"
        @click="lotteryStore.setPosition(o.value)"
      >{{ o.label }}</button>
    </div>
    <span v-else-if="isFullSpec" class="scope-bar__item">球位 <b>全含主副球位</b></span>
    <span v-else class="scope-bar__item">球位 <b>{{ lotteryStore.currentPositionName }}（仅主球位）</b></span>
    <span v-if="specText" class="scope-bar__item">取号 <b>{{ specText }}</b></span>
    <span class="scope-bar__item">样本 <b>{{ data.total_draws }}</b> 期</span>
    <span class="scope-bar__item">{{ data.from }} ~ {{ data.to }}</span>
    <span class="scope-bar__item">最新 <b>第 {{ data.latest_issue }} 期</b></span>
    <span v-if="data.effective_from" class="scope-bar__item">有效起点 <b>{{ data.effective_from }}</b></span>
    <span class="scope-bar__note">仅描述历史分布，不含预测</span>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, computed } from 'vue'
import { useRoute } from 'vue-router'
import { api, type ScopeResult } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsWindowStore } from '@/stores/statsWindow'
import { useStatsCacheStore } from '@/stores/statsCache'

const route = useRoute()
const lotteryStore = useLotteryStore()
const windowStore = useStatsWindowStore()
const statsCache = useStatsCacheStore()
const data = ref<ScopeResult | null>(null)
/** 仅按球位统计的页面开放切换；形态/组合/体检/回测/模拟固定主球位 */
const POSITION_AWARE_PATHS = new Set([
  '/dashboard', '/stats/frequency', '/stats/omission', '/stats/heat',
  '/stats/trend', '/stats/state', '/stats/probability',
])
const canSwitchPosition = computed(() => POSITION_AWARE_PATHS.has(route.path))
const isFullSpec = computed(() => route.path === '/stats/verify')
const specText = computed(() => {
  const balls = lotteryStore.current?.balls || []
  if (isFullSpec.value) return balls.map((s) => `${s.count}/${s.max - s.min + 1}`).join('+')
  const s = balls[canSwitchPosition.value ? lotteryStore.position : 0]
  return s ? `${s.count}/${s.max - s.min + 1}（${s.min}-${s.max}）` : ''
})
let seq = 0

async function load() {
  const code = lotteryStore.currentCode
  if (!code) return
  const cur = ++seq
  const res = await statsCache.fetch<ScopeResult>('scope', { lottery_code: code }, api.scope).catch(() => null)
  if (cur === seq) data.value = res
}

watch(() => [lotteryStore.currentCode, windowStore.window], load, { immediate: true })
</script>

<style scoped>
.scope-bar__pos { display: inline-flex; align-items: center; gap: 2px; padding: 2px; border: 1px solid var(--color-border); border-radius: var(--radius-sm); background: var(--color-bg); }
.scope-bar__pos-label { padding: 0 6px; font-size: var(--fs-xs); color: var(--color-muted); }
.scope-bar__pos-btn {
  appearance: none; border: none; background: transparent; cursor: pointer;
  padding: 3px 9px; border-radius: calc(var(--radius-sm) - 2px);
  font-size: var(--fs-xs); font-weight: 600; color: var(--color-muted);
  transition: background 0.15s, color 0.15s;
}
.scope-bar__pos-btn:hover { color: var(--color-text); }
.scope-bar__pos-btn.is-active { background: var(--color-accent-soft); color: var(--color-accent); box-shadow: inset 0 0 0 1px var(--color-accent); }
</style>
