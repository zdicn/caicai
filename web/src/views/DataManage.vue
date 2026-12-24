<template>
  <div class="page-enter">
    <PageHeader title="数据管理" subtitle="自动更新状态 / 抓取日志 / 导入导出 / 完整性检查" :show-lottery="false" />

    <el-card style="margin-bottom: 16px">
      <template #header>
        <div class="card-header">
          <span>
            自动更新
            <el-tag v-if="autoStatus?.running" type="warning" size="small" style="margin-left: 8px">更新中</el-tag>
          </span>
          <div>
            <el-button size="small" :loading="backfilling" @click="doBackfill">回补历史</el-button>
            <el-button type="primary" size="small" :loading="autoStatus?.running || updating" @click="doUpdateAll" style="margin-left: 8px">
              立即更新全部
            </el-button>
          </div>
        </div>
      </template>
      <el-table :data="fetchLogs" size="small" v-loading="logsLoading" empty-text="暂无抓取记录">
        <el-table-column label="彩种" width="90">
          <template #default="{ row }">{{ codeName(row.lottery_code) }}</template>
        </el-table-column>
        <el-table-column label="触发" width="80">
          <template #default="{ row }">
            <el-tag size="small" :type="row.trigger === 'schedule' ? 'success' : row.trigger === 'startup' ? 'info' : ''">
              {{ row.trigger === 'schedule' ? '定时' : row.trigger === 'startup' ? '启动' : '手动' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="70">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 'ok' ? 'success' : 'danger'">{{ row.status === 'ok' ? '成功' : '失败' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="新增" width="70">
          <template #default="{ row }">{{ row.inserted }}</template>
        </el-table-column>
        <el-table-column label="最新期号" width="100">
          <template #default="{ row }">{{ row.latest_issue || '-' }}</template>
        </el-table-column>
        <el-table-column prop="latest_date" label="开奖日期" width="110" />
        <el-table-column label="时间">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column prop="message" label="信息" show-overflow-tooltip />
      </el-table>
    </el-card>

    <el-card>
      <template #header>
        <div class="card-header">
          <span>数据导入</span>
          <div>
            <el-select v-model="importCode" size="small" style="width: 140px; margin-right: 8px">
              <el-option v-for="l in lotteryStore.lotteries" :key="l.code" :label="l.name" :value="l.code" />
            </el-select>
            <el-button :loading="fetching" @click="doFetch">官方抓取</el-button>
            <el-upload
              :auto-upload="false"
              :show-file-list="false"
              accept=".csv"
              :on-change="onFileChange"
              style="margin-left: 8px"
            >
              <el-button type="primary" :loading="importing">选择 CSV 导入</el-button>
            </el-upload>
          </div>
        </div>
      </template>
      <el-alert type="info" :closable="false" show-icon>
        <template #title>
          CSV 格式：<code>期号,日期,号码[,特别号]</code>（UTF-8，可带表头）；同一格内多个号码用逗号分隔并加引号，例如 <code>2026001,2026-01-01,"01,02,03,04,05,06",09</code>
        </template>
      </el-alert>
      <div v-if="importResult" style="margin-top: 12px">
        <el-alert :type="importResult.failed?.length ? 'warning' : 'success'" :closable="false">
          <template #title>
            导入完成：共 {{ importResult.total }} 条，成功 {{ importResult.inserted }} 条
            <span v-if="importResult.failed?.length">，问题 {{ importResult.failed.length }} 条</span>
          </template>
        </el-alert>
        <el-table v-if="importResult.failed?.length" :data="importResult.failed.slice(0, 10)" size="small" style="margin-top: 8px">
          <el-table-column prop="label" label="问题行" />
        </el-table>
      </div>
    </el-card>

    <el-card style="margin-top: 16px">
      <template #header>
        <div class="card-header">
          <span>开奖数据</span>
          <div>
            <el-select v-model="query.lottery_code" size="small" style="width: 140px" @change="load">
              <el-option v-for="l in lotteryStore.lotteries" :key="l.code" :label="l.name" :value="l.code" />
            </el-select>
            <el-date-picker
              v-model="dateRange"
              type="daterange"
              size="small"
              style="width: 240px; margin-left: 8px"
              value-format="YYYY-MM-DD"
              @change="load"
            />
            <el-button size="small" style="margin-left: 8px" @click="doCheck" :loading="checking">完整性检查</el-button>
            <el-button size="small" type="danger" plain style="margin-left: 8px" @click="clearAll">清空本彩种</el-button>
            <el-select v-model="exportFormat" size="small" style="width: 90px; margin-left: 8px">
              <el-option label="CSV" value="csv" />
              <el-option label="Excel" value="xlsx" />
            </el-select>
            <el-button size="small" style="margin-left: 8px" @click="exportCSV">导出</el-button>
          </div>
        </div>
      </template>
      <el-table :data="list" v-loading="loading" stripe>
        <el-table-column prop="issue" label="期号" width="110" />
        <el-table-column prop="draw_date" label="开奖日期" width="120" />
        <el-table-column label="号码">
          <template #default="{ row }">
            <BallNumber v-for="n in row.numbers.split(',')" :key="n" :value="n" variant="soft" tone="red" size="sm" :pad="true" />
            <BallNumber v-if="row.special" v-for="n in row.special.split(',')" :key="'s'+n" :value="n" variant="soft" tone="blue" size="sm" :pad="true" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="80">
          <template #default="{ row }">
            <el-button size="small" type="danger" link @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-pagination
        v-model:current-page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        :page-sizes="[20, 50, 100]"
        layout="total, sizes, prev, pager, next"
        style="margin-top: 12px; justify-content: flex-end"
        @change="load"
      />
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted, onUnmounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api, type Draw, type FetchLog, type AutoStatus } from '@/api'
import { useLotteryStore } from '@/stores/lottery'
import { useStatsCacheStore } from '@/stores/statsCache'
import PageHeader from '@/components/PageHeader.vue'
import BallNumber from '@/components/BallNumber.vue'

const lotteryStore = useLotteryStore()
const statsCache = useStatsCacheStore()
const list = ref<Draw[]>([])
const total = ref(0)
const loading = ref(false)
const query = reactive({ lottery_code: 'ssq', page: 1, page_size: 50, from: '', to: '' })
const dateRange = ref<[string, string] | null>(null)

const importCode = ref('ssq')
const importing = ref(false)
const importResult = ref<any>(null)
const checking = ref(false)
const fetching = ref(false)
const exportFormat = ref('csv')

const fetchLogs = ref<FetchLog[]>([])
const logsLoading = ref(false)
const autoStatus = ref<AutoStatus | null>(null)
const updating = ref(false)
const backfilling = ref(false)
let pollTimer: number | undefined

async function loadLogs() {
  logsLoading.value = true
  try {
    const [logs, st] = await Promise.all([api.fetchLogs(), api.autoStatus()])
    fetchLogs.value = logs || []
    autoStatus.value = st
  } catch {
    // 忽略轮询错误
  } finally {
    logsLoading.value = false
  }
}

async function doUpdateAll() {
  updating.value = true
  try {
    autoStatus.value = await api.autoUpdate()
    ElMessage.success('已触发全量更新，稍后刷新结果')
    // 轮询等待完成
    const deadline = Date.now() + 60000
    const poll = async () => {
      const st = await api.autoStatus()
      autoStatus.value = st
      if (st.running && Date.now() < deadline) {
        setTimeout(poll, 2000)
      } else {
        await loadLogs()
        load()
        const okCount = Object.keys(st.results || {}).length
        ElMessage[st.last_error && okCount === 0 ? 'error' : 'success'](
          st.last_error ? `更新完成（部分失败: ${st.last_error}）` : `更新完成：${okCount} 个彩种`
        )
      }
    }
    setTimeout(poll, 1500)
  } catch {
    // 错误已由拦截器提示
  } finally {
    updating.value = false
  }
}

function codeName(code: string) {
  return lotteryStore.lotteries.find((l) => l.code === code)?.name || code
}

async function doBackfill() {
  await ElMessageBox.confirm(
    '回补历史：从官方数据源抓取各彩种全部可得历史数据（福彩约 1000 期/彩种，体彩更多），已存在的期号自动跳过。首次使用建议执行一次，耗时约 1-2 分钟。',
    '历史回补',
    { type: 'info' }
  )
  backfilling.value = true
  try {
    const res = await api.backfill()
    const results = res?.results || {}
    const lines = Object.entries(results).map(
      ([code, r]: any) => `${codeName(code)}：新增 ${r.inserted} 期（最新 ${r.latest_issue || '-'}）`
    )
    ElMessageBox.alert(lines.join('<br/>') || '无新增数据', '回补完成', { dangerouslyUseHTMLString: true })
    if (res?.error) ElMessage.warning(res.error)
    statsCache.invalidate()
    loadLogs()
    load()
  } catch {
    // 错误已由拦截器提示
  } finally {
    backfilling.value = false
  }
}

function formatTime(t: string) {
  if (!t) return '-'
  return t.replace('T', ' ').slice(5, 16)
}

async function load() {
  loading.value = true
  try {
    if (dateRange.value) {
      query.from = dateRange.value[0]
      query.to = dateRange.value[1]
    } else {
      query.from = ''
      query.to = ''
    }
    const res = await api.draws(query)
    list.value = res.list
    total.value = res.total
  } finally {
    loading.value = false
  }
}

async function doFetch() {
  fetching.value = true
  importResult.value = null
  try {
    importResult.value = await api.fetchDraws(importCode.value, 30)
    ElMessage.success(`抓取成功 ${importResult.value.inserted} 条`)
    statsCache.invalidate(importCode.value)
    load()
  } catch (e: any) {
    // 错误已由拦截器提示
  } finally {
    fetching.value = false
  }
}

async function onFileChange(file: any) {
  if (!file) return
  importing.value = true
  importResult.value = null
  try {
    importResult.value = await api.importCSV(importCode.value, file.raw)
    ElMessage.success(`导入成功 ${importResult.value.inserted} 条`)
    statsCache.invalidate(importCode.value)
    load()
  } catch (e: any) {
    // 错误已由拦截器提示
  } finally {
    importing.value = false
  }
}

async function remove(row: Draw) {
  await ElMessageBox.confirm(`确认删除期号 ${row.issue}？`, '提示', { type: 'warning' })
  await api.deleteDraw(row.id)
  ElMessage.success('已删除')
  statsCache.invalidate(row.lottery_code)
  load()
}

async function clearAll() {
  await ElMessageBox.confirm('确认清空当前彩种全部数据？此操作不可恢复！', '警告', { type: 'error' })
  const res = await api.deleteBatch(query.lottery_code)
  ElMessage.success(`已删除 ${res.deleted} 条`)
  statsCache.invalidate(query.lottery_code)
  load()
}

async function doCheck() {
  checking.value = true
  try {
    const res = await api.check(query.lottery_code)
    if (res.ok) {
      ElMessage.success(`数据完整：共 ${res.total} 期`)
    } else {
      ElMessageBox.alert(
        `重复期号：${res.duplicates?.join(', ') || '无'}<br/>缺期：${res.gaps?.join('<br/>') || '无'}<br/>号码异常：${res.invalid_balls?.join('<br/>') || '无'}<br/>日期异常：${res.date_issues?.join('<br/>') || '无'}`,
        '完整性检查结果',
        { dangerouslyUseHTMLString: true }
      )
    }
  } finally {
    checking.value = false
  }
}

function exportCSV() {
  window.open(api.exportURL('draws/export', { lottery_code: query.lottery_code, format: exportFormat.value }), '_blank')
}

onMounted(async () => {
  await lotteryStore.load()
  query.lottery_code = lotteryStore.currentCode
  importCode.value = lotteryStore.currentCode
  load()
  loadLogs()
  // 每 30s 轮询抓取状态；有更新在进行时加密到 3s
  pollTimer = window.setInterval(loadLogs, 30000)
})

onUnmounted(() => {
  if (pollTimer) clearInterval(pollTimer)
})
</script>

<style scoped>
.card-header { display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 8px; }
.ball-tag { margin-right: 4px; }
:deep(.ball-num + .ball-num) { margin-left: 4px; }
</style>