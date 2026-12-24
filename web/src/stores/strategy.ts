import { defineStore } from 'pinia'
import { api } from '@/api'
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
    persisted: false,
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
    /** 以服务端持久化的活动配置为准；首次使用时把本地配置同步给服务端 */
    async hydrate() {
      try {
        const res = await api.strategyConfig()
        if (res?.active) {
          this.config = normalizeStrategyConfig(res.active)
          localStorage.setItem(STORAGE_KEY, JSON.stringify(this.config))
          this.presetKey = this.activePreset
        } else {
          await api.strategySave(this.config)
        }
        this.persisted = true
      } catch {
        // 服务端不可用时使用本地配置，不影响页面展示
      }
    },
    commit() {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(this.config))
      this.presetKey = this.activePreset
      api.strategySave(this.config)
        .then(() => { this.persisted = true })
        .catch(() => { this.persisted = false })
    },
    setField<K extends keyof StrategyConfig>(key: K, value: StrategyConfig[K]) {
      this.config = normalizeStrategyConfig({ ...this.config, [key]: value })
      this.commit()
    },
    setStrategy(kind: StrategyKind) {
      this.setField('strategy', kind)
    },
    applyPreset(key: string) {
      const p = STRATEGY_PRESETS.find((x) => x.key === key)
      if (!p) return
      this.config = { ...p.config }
      this.commit()
    },
    reset() {
      this.applyPreset('balanced')
    },
  },
})
