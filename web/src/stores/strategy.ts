import { defineStore } from 'pinia'
import {
  DEFAULT_STRATEGY_CONFIG,
  STRATEGY_PRESETS,
  normalizeStrategyConfig,
  type StrategyConfig,
  type StrategyKind,
} from '@/domain/strategy'

const STORAGE_KEY = 'caipiao.strategy_config'

function load(): StrategyConfig {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    return normalizeStrategyConfig(raw ? JSON.parse(raw) : null)
  } catch {
    return { ...DEFAULT_STRATEGY_CONFIG }
  }
}

export const useStrategyStore = defineStore('strategy', {
  state: () => ({
    config: load(),
    presetKey: 'balanced',
  }),
  getters: {
    /** 传给后端 /stats/verify 的 config query 值 */
    configJSON(): string {
      return JSON.stringify(this.config)
    },
    /** 当前配置与哪个预设一致，否则为 custom */
    activePreset(): string {
      const cur = JSON.stringify(this.config)
      const found = STRATEGY_PRESETS.find((p) => JSON.stringify(p.config) === cur)
      return found ? found.key : 'custom'
    },
  },
  actions: {
    setField<K extends keyof StrategyConfig>(key: K, value: StrategyConfig[K]) {
      this.config = normalizeStrategyConfig({ ...this.config, [key]: value })
      localStorage.setItem(STORAGE_KEY, JSON.stringify(this.config))
    },
    setStrategy(kind: StrategyKind) {
      this.setField('strategy', kind)
    },
    applyPreset(key: string) {
      const p = STRATEGY_PRESETS.find((x) => x.key === key)
      if (!p) return
      this.config = { ...p.config }
      this.presetKey = p.key
      localStorage.setItem(STORAGE_KEY, JSON.stringify(this.config))
    },
    reset() {
      this.applyPreset('balanced')
    },
  },
})
