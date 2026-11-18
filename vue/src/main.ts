import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { ElLoading } from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import {
  Van,
  Key,
  Connection,
  SwitchButton,
  CircleCheck,
  Refresh,
  Lightning,
  User,
  Odometer,
  Lock,
  Box,
  Setting,
  Monitor,
  Sunny,
  Moon,
  Management,
  Expand,
  Fold,
} from '@element-plus/icons-vue'
import { setupPWA } from './pwa'
import { setupChunkReload } from './chunkReload'

import App from './App.vue'
import router from './router'
import { useThemeStore } from './stores/theme'
import { APP_VERSION } from './services/api'
import './assets/styles/main.css'

// Plant client version cookie to support Blue/Green Nginx routing on page reloads
if (typeof document !== 'undefined') {
  document.cookie = `client_version=${APP_VERSION}; path=/; SameSite=Lax`
}

const app = createApp(App)
const pinia = createPinia()

// Register essential Element Plus icons only to minimize runtime memory footprint
const icons = {
  Van,
  Key,
  Connection,
  SwitchButton,
  CircleCheck,
  Refresh,
  Lightning,
  User,
  Odometer,
  Lock,
  Box,
  Setting,
  Monitor,
  Sunny,
  Moon,
  Management,
  Expand,
  Fold,
}

for (const [key, component] of Object.entries(icons)) {
  app.component(key, component)
}

app.use(pinia)
app.use(router)
app.use(ElLoading)

// Setup PWA service worker with page-navigation update activation
setupPWA(router)

// Setup auto-reload for missing asset chunks (e.g. 404 after deploy without Service Worker)
setupChunkReload(router)

// Initialize theme preference (light/dark/system default)
const themeStore = useThemeStore()
themeStore.initTheme()

app.mount('#app')
