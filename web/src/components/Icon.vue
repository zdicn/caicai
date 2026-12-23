<template>
  <span class="icon" :class="`icon--${name}`" aria-hidden="true">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
      <!-- gauge 仪表盘 -->
      <template v-if="name === 'gauge'">
        <path d="M12 15l3.5-5.5" />
        <path d="M20.5 15.5a9 9 0 1 0-17 0" />
        <circle cx="12" cy="15" r="1.4" fill="currentColor" stroke="none" />
      </template>
      <!-- database 数据库 -->
      <template v-else-if="name === 'database'">
        <ellipse cx="12" cy="5.5" rx="7.5" ry="2.8" />
        <path d="M4.5 5.5v13c0 1.55 3.36 2.8 7.5 2.8s7.5-1.25 7.5-2.8v-13" />
        <path d="M4.5 12c0 1.55 3.36 2.8 7.5 2.8s7.5-1.25 7.5-2.8" />
      </template>
      <!-- bar-chart 柱状图 -->
      <template v-else-if="name === 'bar-chart'">
        <path d="M4 20h16" />
        <path d="M6.5 20V12" />
        <path d="M12 20V5" />
        <path d="M17.5 20v-5" />
      </template>
      <!-- clock 遗漏 -->
      <template v-else-if="name === 'clock'">
        <circle cx="12" cy="12" r="8.5" />
        <path d="M12 7.5V12l3 2" />
      </template>
      <!-- flame 冷热 -->
      <template v-else-if="name === 'flame'">
        <path d="M12 3.5s5.5 4.2 5.5 9a5.5 5.5 0 1 1-11 0c0-2 1-3.8 2.2-5.2.4 1.6 1.3 2.6 2.3 2.9-.6-2.3-.2-4.6 1-6.7z" />
      </template>
      <!-- trend 走势 -->
      <template v-else-if="name === 'trend'">
        <path d="M4 19.5h16" />
        <path d="M4.5 15l4.5-5 3.5 3 6-7.5" />
        <path d="M14.5 5.5H18.5V9.5" />
      </template>
      <!-- scale 形态 -->
      <template v-else-if="name === 'scale'">
        <path d="M12 4v16" />
        <path d="M5 8h14" />
        <path d="M5 8l-2.2 5.2a3 3 0 0 0 4.4 0L5 8z" />
        <path d="M19 8l-2.2 5.2a3 3 0 0 0 4.4 0L19 8z" />
      </template>
      <!-- link 组合 -->
      <template v-else-if="name === 'link'">
        <path d="M10 14a4 4 0 0 0 5.66 0l2.83-2.83a4 4 0 1 0-5.66-5.66L11.5 6.84" />
        <path d="M14 10a4 4 0 0 0-5.66 0L5.5 12.84a4 4 0 1 0 5.66 5.66L12.5 17.16" />
      </template>
      <!-- flask 科学概率 -->
      <template v-else-if="name === 'flask'">
        <path d="M9.5 3.5h5" />
        <path d="M10 3.5v5.2L4.8 17.6A2 2 0 0 0 6.6 20.5h10.8a2 2 0 0 0 1.8-2.9L14 8.7V3.5" />
        <path d="M7.5 14.5h9" />
      </template>
      <!-- target 回测 -->
      <template v-else-if="name === 'target'">
        <circle cx="12" cy="12" r="8.5" />
        <circle cx="12" cy="12" r="4.5" />
        <circle cx="12" cy="12" r="1" fill="currentColor" stroke="none" />
      </template>
      <!-- dice 模拟 -->
      <template v-else-if="name === 'dice'">
        <rect x="4" y="4" width="16" height="16" rx="3" />
        <circle cx="9" cy="9" r="1.1" fill="currentColor" stroke="none" />
        <circle cx="15" cy="15" r="1.1" fill="currentColor" stroke="none" />
        <circle cx="15" cy="9" r="1.1" fill="currentColor" stroke="none" />
        <circle cx="9" cy="15" r="1.1" fill="currentColor" stroke="none" />
      </template>
      <!-- chevron-right -->
      <template v-else-if="name === 'chevron-right'">
        <path d="M9 5.5l6.5 6.5L9 18.5" />
      </template>
      <!-- chevron-down -->
      <template v-else-if="name === 'chevron-down'">
        <path d="M5.5 9l6.5 6.5L18.5 9" />
      </template>
      <!-- check -->
      <template v-else-if="name === 'check'">
        <path d="M4.5 12.5l5 5 10-11" />
      </template>
      <!-- sidebar-collapse -->
      <template v-else-if="name === 'collapse'">
        <path d="M15 5.5L8.5 12l6.5 6.5" />
        <path d="M4.5 4.5v15" />
      </template>
    </svg>
  </span>
</template>

<script setup lang="ts">
withDefaults(
  defineProps<{
    name:
      | 'gauge' | 'database' | 'bar-chart' | 'clock' | 'flame' | 'trend'
      | 'scale' | 'link' | 'flask' | 'target' | 'dice'
      | 'chevron-right' | 'chevron-down' | 'check' | 'collapse'
  }>(),
  {}
)
</script>

<style scoped>
.icon { display: inline-flex; align-items: center; justify-content: center; }
.icon svg { width: 1em; height: 1em; }
</style>