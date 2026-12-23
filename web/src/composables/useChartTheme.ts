import { ref, onMounted, onBeforeUnmount } from 'vue'
import { SURFACE } from '@/utils/chartPalette'

/**
 * ECharts 主题适配：监听系统暗色模式，返回当前主题色配置
 */
/** ECharts 悬浮卡统一视觉：暖/冷表面 + 发丝边框 + 等宽数字 */
export function tooltipStyle(isDark: boolean) {
  const s = isDark ? SURFACE.dark : SURFACE.light
  return {
    backgroundColor: s.bg,
    borderColor: s.border,
    borderWidth: 1,
    padding: [8, 12],
    textStyle: { color: s.text, fontSize: 12 },
    extraCssText: 'box-shadow: 0 8px 24px rgba(15,18,23,0.16); border-radius: 6px; font-family: "IBM Plex Mono", "Noto Sans SC", sans-serif;',
  }
}

export function useChartTheme() {
  const isDark = ref(false)
  const mediaQuery = window.matchMedia('(prefers-color-scheme: dark)')

  function update() {
    isDark.value = mediaQuery.matches
  }

  onMounted(() => {
    update()
    mediaQuery.addEventListener('change', update)
  })

  onBeforeUnmount(() => {
    mediaQuery.removeEventListener('change', update)
  })

  // ECharts 主题色配置
  const chartTheme = {
    light: {
      textColor: '#5b6472',
      axisLineColor: '#c8ced8',
      splitLineColor: '#e4e7ec',
      backgroundColor: 'transparent',
    },
    dark: {
      textColor: '#9aa3b2',
      axisLineColor: '#3a404b',
      splitLineColor: '#272c35',
      backgroundColor: 'transparent',
    },
  }

  function getTheme() {
    return isDark.value ? chartTheme.dark : chartTheme.light
  }

  return { isDark, getTheme }
}