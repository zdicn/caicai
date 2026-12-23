import { defineStore } from 'pinia'

export type StatsWindow = 'effective' | 'year' | 'recent200' | 'recent500' | 'all'

export const WINDOW_OPTIONS: { value: StatsWindow; label: string; hint: string }[] = [
  { value: 'effective', label: '有效区间', hint: '排除已验证的结构断点（大乐透 2014 起），默认口径' },
  { value: 'year', label: '当年', hint: '仅当年开奖；样本小，仅作近期观察' },
  { value: 'recent200', label: '近 200 期', hint: '短窗口，噪声较大' },
  { value: 'recent500', label: '近 500 期', hint: '中窗口，兼顾灵敏与稳定' },
  { value: 'all', label: '全部历史', hint: '含大乐透 2007–2013 非平稳档案，慎用' },
]

const STORAGE_KEY = 'caipiao.stats_window'

export const useStatsWindowStore = defineStore('statsWindow', {
  state: () => ({
    window: (localStorage.getItem(STORAGE_KEY) || 'effective') as StatsWindow,
  }),
  getters: {
    current(): (typeof WINDOW_OPTIONS)[number] {
      return WINDOW_OPTIONS.find((o) => o.value === this.window) || WINDOW_OPTIONS[0]
    },
  },
  actions: {
    setWindow(w: StatsWindow) {
      this.window = w
      localStorage.setItem(STORAGE_KEY, w)
    },
  },
})
