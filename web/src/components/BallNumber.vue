<template>
  <span
    class="ball-num"
    :class="[`ball-num--${variant}`, `ball-num--${tone}`, `ball-num--${size}`]"
    :title="title"
  >{{ display }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue'

/**
 * 球号展示组件 —— 替代 el-tag 的"球"视觉
 * variant: solid 实色球 / soft 浅底球（表格内嵌更轻）
 * tone:    red / blue / amber / green / neutral
 * size:    sm / md / lg
 */
const props = withDefaults(
  defineProps<{
    value: number | string
    variant?: 'solid' | 'soft'
    tone?: 'red' | 'blue' | 'amber' | 'green' | 'neutral'
    size?: 'sm' | 'md' | 'lg'
    pad?: boolean // 数字补零到两位
    title?: string
  }>(),
  { variant: 'solid', tone: 'red', size: 'md', pad: false }
)

const display = computed(() => {
  const v = String(props.value)
  return props.pad && /^\d+$/.test(v) ? v.padStart(2, '0') : v
})
</script>