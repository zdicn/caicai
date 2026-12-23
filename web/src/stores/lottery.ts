import { defineStore } from 'pinia'
import { api, type Lottery } from '@/api'

const STORAGE_KEY = 'caipiao.current_code'

export const useLotteryStore = defineStore('lottery', {
  state: () => ({
    lotteries: [] as Lottery[],
    currentCode: localStorage.getItem(STORAGE_KEY) || 'ssq',
    position: Number(new URLSearchParams(window.location.search).get('pos') || 0) || 0,
    loading: false,
  }),
  getters: {
    current(): Lottery | undefined {
      return this.lotteries.find((l) => l.code === this.currentCode)
    },
    /** 当前彩种的全部球位（0=主球位，其余为蓝球/后区/特别号/各位） */
    positionOptions(): { value: number; name: string; label: string }[] {
      const balls = this.current?.balls || []
      return balls.map((b, i) => ({
        value: i,
        name: b.name,
        label: i === 0 ? `${b.name}（主）` : b.name,
      }))
    },
    currentPositionName(): string {
      return this.positionOptions[this.position]?.name || '主球位'
    },
  },
  actions: {
    async load() {
      this.loading = true
      try {
        this.lotteries = await api.lotteries()
        if (this.lotteries.length && !this.lotteries.find((l) => l.code === this.currentCode)) {
          this.setCode(this.lotteries[0].code)
        }
        this.setPosition(this.position)
      } finally {
        this.loading = false
      }
    },
    setCode(code: string) {
      this.currentCode = code
      this.position = 0
      localStorage.setItem(STORAGE_KEY, code)
    },
    setPosition(p: number) {
      const max = (this.current?.balls?.length || 1) - 1
      this.position = p >= 0 && p <= max ? p : 0
    },
  },
})