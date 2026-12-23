import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import './styles/tokens.css'
import App from './App.vue'
import router from './router'
import { setWindowProvider } from './api'
import { useStatsWindowStore } from './stores/statsWindow'

// 跟随系统暗色模式切换 Element Plus 主题
const mq = window.matchMedia('(prefers-color-scheme: dark)')
function applyTheme(dark: boolean) {
  document.documentElement.classList.toggle('dark', dark)
}
applyTheme(mq.matches)
mq.addEventListener('change', (e) => applyTheme(e.matches))

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.use(ElementPlus)
setWindowProvider(() => useStatsWindowStore().window)
app.mount('#app')