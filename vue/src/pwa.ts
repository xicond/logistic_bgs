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
      console.log('[PWA] New version detected in background. Will apply cleanly on page change.')
    },
    onOfflineReady() {
      console.log('[PWA] Application cached and ready for offline use.')
    },
    onRegisteredSW(_swUrl, registration) {
      if (registration) {
        const checkForUpdates = () => {
          if (navigator.onLine) {
            registration.update().catch(() => {})
          }
        }

        // Periodically check for updated assets every 60 seconds
        setInterval(checkForUpdates, 60 * 1000)

        // Immediately check for updates when tab becomes active or network reconnects
        document.addEventListener('visibilitychange', () => {
          if (document.visibilityState === 'visible') {
            checkForUpdates()
          }
        })
        window.addEventListener('online', checkForUpdates)
      }
    },
  })

  // Intercept route changes: if a new service worker version is waiting,
  // tell it to skipWaiting, wait for it to take control, and then navigate to targetPath.
  router.beforeEach(async (to, from) => {
    if (hasUpdateWaiting && from.name && to.path !== from.path) {
      hasUpdateWaiting = false
      const targetPath =
        to.fullPath.startsWith('/') && !to.fullPath.startsWith('//') ? to.fullPath : '/dashboard'

      console.log('[PWA] Page change detected with waiting update. Activating new Service Worker...')

      if ('serviceWorker' in navigator && navigator.serviceWorker.controller) {
        let hasNavigated = false
        const navigateToTarget = () => {
          if (!hasNavigated) {
            hasNavigated = true
            console.log('[PWA] New Service Worker active. Navigating to:', targetPath)
            window.location.href = targetPath
          }
        }

        // Wait until new Service Worker controls this client
        navigator.serviceWorker.addEventListener('controllerchange', navigateToTarget, { once: true })

        if (updateServiceWorker) {
          await updateServiceWorker(false).catch(() => {})
        }

        // Fallback safety timeout if controllerchange doesn't trigger
        setTimeout(navigateToTarget, 1000)
        return false
      }

      if (updateServiceWorker) {
        await updateServiceWorker(true).catch(() => {})
      } else {
        window.location.href = targetPath
      }
      return false
    }
  })
}
