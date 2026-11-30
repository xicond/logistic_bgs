import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { VitePWA } from 'vite-plugin-pwa'
import { fileURLToPath, URL } from 'node:url'
import http from 'node:http'
import { readFileSync } from 'node:fs'

const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf-8'))
const appVersion = process.env.VITE_APP_VERSION || pkg.version || '1.0.0'
const keepAliveAgent = new http.Agent({ keepAlive: true, maxSockets: 100 })

// https://vite.dev/config/
export default defineConfig({
  define: {
    __APP_VERSION__: JSON.stringify(appVersion),
  },
  plugins: [
    vue(),
    AutoImport({
      resolvers: [ElementPlusResolver()],
      dts: false,
    }),
    Components({
      resolvers: [ElementPlusResolver()],
      dts: false,
    }),
    VitePWA({
      registerType: 'prompt',
      devOptions: {
        enabled: true,
        suppressWarnings: true,
      },
      includeAssets: ['favicon.ico', 'favicon.svg', 'logo.svg'],
      manifest: {
        name: 'Logistic BGS - Enterprise Logistics Platform',
        short_name: 'Logistic BGS',
        description: 'High Performance Enterprise Logistics & Fleet Management System',
        theme_color: '#0f172a',
        background_color: '#0f172a',
        display: 'standalone',
        icons: [
          {
            src: '/logo.svg',
            sizes: '192x192',
            type: 'image/svg+xml',
            purpose: 'any maskable',
          },
          {
            src: '/logo.svg',
            sizes: '512x512',
            type: 'image/svg+xml',
            purpose: 'any maskable',
          },
        ],
      },
      workbox: {
        clientsClaim: true,
        cleanupOutdatedCaches: true,
        globPatterns: ['**/*.{js,css,html,svg,png,ico,woff2}'],
        navigateFallback: '/index.html',
        navigateFallbackDenylist: [/^\/api/, /^\/ping/, /^\/probe/],
        runtimeCaching: [
          {
            urlPattern: /^https:\/\/fonts\.(?:googleapis|gstatic)\.com\/.*/i,
            handler: 'CacheFirst',
            options: {
              cacheName: 'google-fonts-cache',
              expiration: {
                maxEntries: 10,
                maxAgeSeconds: 60 * 60 * 24 * 365, // 1 year
              },
              cacheableResponse: {
                statuses: [0, 200],
              },
            },
          },
        ],
      },
    }),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  build: {
    target: 'esnext',
    cssCodeSplit: true,
    minify: 'esbuild',
    rollupOptions: {
      output: {
        manualChunks(id: string) {
          if (
            id.includes('node_modules/vue/') ||
            id.includes('node_modules/vue-router/') ||
            id.includes('node_modules/pinia/') ||
            id.includes('node_modules/@vueuse/')
          ) {
            return 'vendor-vue'
          }
          if (id.includes('node_modules/@element-plus/icons-vue')) {
            return 'vendor-element-icons'
          }
          if (
            id.includes('node_modules/element-plus/es/components/table') ||
            id.includes('node_modules/element-plus/es/components/table-v2')
          ) {
            return 'vendor-element-table'
          }
          if (
            id.includes('node_modules/element-plus/es/components/date-picker') ||
            id.includes('node_modules/element-plus/es/components/time-picker') ||
            id.includes('node_modules/dayjs')
          ) {
            return 'vendor-element-datepicker'
          }
          if (
            id.includes('node_modules/element-plus/es/components/select') ||
            id.includes('node_modules/element-plus/es/components/tree-select')
          ) {
            return 'vendor-element-select'
          }
          if (
            id.includes('node_modules/element-plus/') ||
            id.includes('node_modules/@element-plus/') ||
            id.includes('node_modules/@popperjs/') ||
            id.includes('node_modules/async-validator') ||
            id.includes('node_modules/@ctrl/tinycolor')
          ) {
            return 'vendor-element-core'
          }
        },
      },
    },
    chunkSizeWarningLimit: 1000,
  },
  server: {
    host: '0.0.0.0',
    port: 5173,
    watch: {
      usePolling: false,
      ignored: ['**/node_modules/**', '**/dist/**', '**/dev-dist/**', '**/.git/**', '**/*.d.ts', '**/.gemini/**'],
    },
    hmr: {
      clientPort: Number(process.env.VITE_HMR_PORT) || 80,
    },
    proxy: {
      '/api': {
        target: process.env.VITE_BACKEND_URL || 'http://api:8080',
        changeOrigin: true,
        agent: keepAliveAgent,
        timeout: 120000,
      },
      '/ping': {
        target: process.env.VITE_BACKEND_URL || 'http://api:8080',
        changeOrigin: true,
        agent: keepAliveAgent,
      },
      '/probe': {
        target: process.env.VITE_BACKEND_URL || 'http://api:8080',
        changeOrigin: true,
        agent: keepAliveAgent,
      },
    },
  },
})
