import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/dashboard' },
    {
      path: '/dashboard',
      name: 'dashboard',
      component: () => import('@/views/Dashboard.vue'),
      meta: { title: '总览', theme: 'data' },
    },
    {
      path: '/data',
      name: 'data',
      component: () => import('@/views/DataManage.vue'),
      meta: { title: '数据管理', theme: 'data' },
    },
    {
      path: '/stats/frequency',
      name: 'frequency',
      component: () => import('@/views/Frequency.vue'),
      meta: { title: '频率统计', theme: 'analysis' },
    },
    {
      path: '/stats/omission',
      name: 'omission',
      component: () => import('@/views/Omission.vue'),
      meta: { title: '遗漏分析', theme: 'analysis' },
    },
    {
      path: '/stats/heat',
      name: 'heat',
      component: () => import('@/views/Heat.vue'),
      meta: { title: '冷热分布', theme: 'analysis' },
    },
    {
      path: '/stats/trend',
      name: 'trend',
      component: () => import('@/views/Trend.vue'),
      meta: { title: '走势图', theme: 'analysis' },
    },
    {
      path: '/stats/state',
      name: 'state',
      component: () => import('@/views/State.vue'),
      meta: { title: '状态走线', theme: 'analysis' },
    },
    {
      path: '/stats/shape',
      name: 'shape',
      component: () => import('@/views/Shape.vue'),
      meta: { title: '形态统计', theme: 'analysis' },
    },
    {
      path: '/stats/combo',
      name: 'combo',
      component: () => import('@/views/Combo.vue'),
      meta: { title: '组合分析', theme: 'analysis' },
    },
    {
      path: '/stats/backtest',
      name: 'backtest',
      component: () => import('@/views/Backtest.vue'),
      meta: { title: '历史回测', theme: 'analysis' },
    },
    {
      path: '/stats/verify',
      name: 'verify',
      component: () => import('@/views/Verify.vue'),
      meta: { title: '留样核验', theme: 'analysis' },
    },
    {
      path: '/stats/simulate',
      name: 'simulate',
      component: () => import('@/views/Simulate.vue'),
      meta: { title: '蒙特卡洛模拟', theme: 'analysis' },
    },
    {
      path: '/stats/audit',
      name: 'audit',
      component: () => import('@/views/Audit.vue'),
      meta: { title: '随机性体检', theme: 'analysis' },
    },
    {
      path: '/stats/probability',
      name: 'probability',
      component: () => import('@/views/Probability.vue'),
      meta: { title: '科学概率', theme: 'analysis' },
    },
    {
      path: '/stats/community',
      name: 'community',
      component: () => import('@/views/Community.vue'),
      meta: { title: '社区策略实验室', theme: 'analysis' },
    },
    {
      path: '/ledger',
      name: 'ledger',
      component: () => import('@/views/Ledger.vue'),
      meta: { title: '前瞻台账', theme: 'analysis' },
    },
  ],
})

export default router