import { registerSW } from 'virtual:pwa-register'
import type { Router } from 'vue-router'

let hasUpdateWaiting = false
let updateServiceWorker: ((reloadPage?: boolean) => Promise<void>) | null = null

/**
 * Sets up PWA service worker with deferred update activation.
 * New assets are detected in the background, but only applied when the user
 * navigates to a different page route, preventing mid-operation disruption.
 */
export function setupPWA(router: Router) {
  updateServiceWorker = registerSW({
    immediate: true,
    onNeedRefresh() {
      hasUpdateWaiting = true
      console.log('[PWA] New version detected in background. Will apply on page change.')
    },
    onOfflineReady() {
      console.log('[PWA] Application cached and ready for offline use.')
    },
    onRegisteredSW(_swUrl, registration) {
      if (registration) {
        // Periodically check for updated assets every 60 seconds
        setInterval(() => {
          registration.update().catch(() => {})
        }, 60 * 1000)
      }
    },
  })

  // Intercept route changes: if a new service worker version is waiting,
  // apply it and perform a clean full-page navigation to the target route.
  router.beforeEach((to, from) => {
    if (hasUpdateWaiting && from.name && to.path !== from.path) {
      hasUpdateWaiting = false
      if (updateServiceWorker) {
        updateServiceWorker(false).catch(() => {})
      }
      const targetPath = to.fullPath.startsWith('/') && !to.fullPath.startsWith('//') ? to.fullPath : '/dashboard'
      window.location.href = targetPath
      return false
    }
  })
}

/**
 * Returns whether a service worker update is waiting to be applied.
 */
export function isPWAUpdateWaiting(): boolean {
  return hasUpdateWaiting
}
