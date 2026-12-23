import { defineStore } from 'pinia'
import { getActiveWindow } from '@/api'

type StatsParams = Record<string, any>
type Loader<T> = (params: StatsParams) => Promise<T>

/**
 * 统计结果缓存（前端内存，会话级）
 *
 * key = 统计类型 + 参数序列化，保证同参数同彩种复用结果；
 * 数据导入/删除后调用 invalidate(code) 失效对应彩种缓存。
 */
export const useStatsCacheStore = defineStore('statsCache', {
  state: () => ({
    cache: new Map<string, any>(),
    inflight: new Map<string, Promise<any>>(),
  }),
  actions: {
    key(kind: string, params: StatsParams): string {
      const sorted = Object.keys(params)
        .filter((k) => params[k] !== undefined && params[k] !== '')
        .sort()
        .map((k) => `${k}=${params[k]}`)
        .join(';')
      return `${kind}:${sorted};window=${getActiveWindow()}`
    },
    /** 带缓存取数：命中直接返回；并发请求合并（in-flight 去重） */
    async fetch<T>(kind: string, params: StatsParams, loader: Loader<T>): Promise<T> {
      const k = this.key(kind, params)
      if (this.cache.has(k)) {
        return this.cache.get(k) as T
      }
      const pending = this.inflight.get(k)
      if (pending) {
        return pending as Promise<T>
      }
      const p = loader(params)
        .then((res) => {
          this.cache.set(k, res)
          return res
        })
        .finally(() => {
          this.inflight.delete(k)
        })
      this.inflight.set(k, p)
      return p
    },
    /** 失效：指定彩种相关的所有缓存（key 中含该 code 参数） */
    invalidate(code?: string) {
      if (!code) {
        this.cache.clear()
        return
      }
      for (const k of Array.from(this.cache.keys())) {
        if (k.includes(`lottery_code=${code}`)) {
          this.cache.delete(k)
        }
      }
    },
  },
})