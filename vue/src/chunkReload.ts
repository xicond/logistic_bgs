import type { Router } from 'vue-router'

const RELOAD_STORAGE_KEY = 'last_chunk_reload'
const RELOAD_TIMEOUT_MS = 15000

/**
 * Checks if the given error is related to failing to load an asset chunk
 * (common during/after a new deployment where hashes change and return 404).
 */
export function isChunkLoadError(error: unknown): boolean {
  if (!error) return false
  const msg = typeof error === 'string' ? error : (error as Error).message || String(error)
  return (
    msg.includes('Failed to fetch dynamically imported module') ||
    msg.includes('Importing a module script failed') ||
    msg.includes('error loading dynamically imported module') ||
    msg.includes('Loading chunk') ||
    msg.includes('Loading CSS chunk')
  )
}

/**
 * Attempts a clean update and navigation when missing/outdated asset chunks are encountered.
 * Coordinates with Service Worker (PWA) to ensure stale precached HTML/chunks are bypassed.
 */
export async function triggerChunkReload(targetUrl?: string): Promise<void> {
  if (typeof window === 'undefined') return

  const lastReload = sessionStorage.getItem(RELOAD_STORAGE_KEY)
  const now = Date.now()

  // Prevent infinite reload loop if asset is permanently broken or server has continuous errors
  if (lastReload && now - Number(lastReload) < RELOAD_TIMEOUT_MS) {
    console.error(
      '[ChunkReload] Chunk loading failed repeatedly within 15s. Halting auto-reload to avoid infinite loop.'
    )
    return
  }

  sessionStorage.setItem(RELOAD_STORAGE_KEY, String(now))
  console.warn(
    '[ChunkReload] Missing asset/chunk hash detected (404/preload error). Synchronizing with Service Worker and reloading...'
  )

  const destination =
    targetUrl && targetUrl.startsWith('/') && !targetUrl.startsWith('//')
      ? targetUrl
      : window.location.pathname + window.location.search

  // 1. If Service Worker is controlling the client, force it to skip waiting and activate new version
  if ('serviceWorker' in navigator) {
    try {
      const reg = await navigator.serviceWorker.getRegistration()
      if (reg) {
        // If a new worker is waiting, tell it to take over immediately
        if (reg.waiting) {
          let hasNavigated = false
          const navigate = () => {
            if (!hasNavigated) {
              hasNavigated = true
              window.location.href = destination
            }
          }

          navigator.serviceWorker.addEventListener('controllerchange', navigate, { once: true })
          reg.waiting.postMessage({ type: 'SKIP_WAITING' })

          // Safety timeout in case controllerchange doesn't fire
          setTimeout(navigate, 1000)
          return
        }

        // Force check for newest sw.js and manifests from network
        await reg.update().catch(() => {})
      }
    } catch (e) {
      console.warn('[ChunkReload] Service worker synchronization error:', e)
    }
  }

  // 2. Fallback direct navigation
  window.location.href = destination
}

/**
 * Sets up global chunk reload handlers:
 * 1. window 'vite:preloadError' event (catches preloaded chunks / dynamic imports).
 * 2. router.onError hook (catches lazy-loaded route component import errors).
 */
export function setupChunkReload(router: Router) {
  if (typeof window === 'undefined') return

  // Vite's built-in event for dynamic import preload failures
  window.addEventListener('vite:preloadError', (event) => {
    console.warn('[ChunkReload] vite:preloadError event detected:', event)
    if (event && typeof (event as Event).preventDefault === 'function') {
      ;(event as Event).preventDefault()
    }
    triggerChunkReload()
  })

  // Vue Router error handler for lazy routes
  router.onError((error, to) => {
    if (isChunkLoadError(error)) {
      console.warn('[ChunkReload] router.onError detected chunk load failure:', error)
      triggerChunkReload(to?.fullPath)
    } else {
      console.error('[Router Error]', error)
    }
  })
}
