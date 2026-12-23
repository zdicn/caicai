<template>
  <div class="page-head">
    <div>
      <div class="page-head__title">
        <h1>{{ title }}</h1>
        <span v-if="lotteryName" class="page-head__lottery">
          <span class="ball-num" :class="lotteryTone">{{ lotteryCode }}</span>
          {{ lotteryName }}
        </span>
      </div>
      <p v-if="subtitle" class="page-head__sub">{{ subtitle }}</p>
    </div>
    <div v-if="$slots.actions" class="page-head__actions">
      <slot name="actions" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useLotteryStore } from '@/stores/lottery'

/**
 * 统一页头：标题 + 副标题 + 彩种徽标 + 操作区
 * 页面内容卡片不再重复标题；操作控件统一放 actions 插槽。
 */
const props = withDefaults(
  defineProps<{ title: string; subtitle?: string; showLottery?: boolean }>(),
  { subtitle: '', showLottery: true }
)

const store = useLotteryStore()
const lotteryName = computed(() => (props.showLottery ? store.current?.name || '' : ''))
const lotteryCode = computed(() => store.currentCode)
const lotteryTone = computed(() => {
  const spec = store.current?.balls?.[0]
  return spec && /蓝|后区|特别/.test(spec.name) ? 'ball-num--blue' : 'ball-num--red'
})
</script>