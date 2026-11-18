import type { Router } from 'vue-router'

const RELOAD_STORAGE_KEY = 'last_chunk_reload'
const RELOAD_TIMEOUT_MS = 10000

/**
 * Checks if the given error is related to failing to load an asset chunk
 * (common during/after a new deployment where hashes change and return 404).
 */
function isChunkLoadError(error: unknown): boolean {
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
 * Attempts a full page reload or navigation to get the freshest index.html and asset chunks.
 * Includes loop prevention so it does not endlessly reload if the asset is truly missing.
 */
function triggerChunkReload(targetUrl?: string) {
  if (typeof window === 'undefined') return

  const lastReload = sessionStorage.getItem(RELOAD_STORAGE_KEY)
  const now = Date.now()

  // Prevent infinite reload loop if asset is permanently broken or server issue
  if (lastReload && now - Number(lastReload) < RELOAD_TIMEOUT_MS) {
    console.error(
      '[ChunkReload] Chunk loading failed repeatedly within 10s. Halting auto-reload to avoid infinite loop.'
    )
    return
  }

  sessionStorage.setItem(RELOAD_STORAGE_KEY, String(now))
  console.warn(
    '[ChunkReload] Missing asset/chunk hash detected (404). Reloading page to fetch latest version...'
  )

  if (targetUrl && targetUrl.startsWith('/') && !targetUrl.startsWith('//')) {
    window.location.href = targetUrl
  } else {
    window.location.reload()
  }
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
    if (event && typeof (event as Event).preventDefault === 'function') {
      ; (event as Event).preventDefault()
    }
    triggerChunkReload()
  })

  // Vue Router error handler for lazy routes
  router.onError((error, to) => {
    if (isChunkLoadError(error)) {
      triggerChunkReload(to?.fullPath)
    } else {
      console.error('[Router Error]', error)
    }
  })
}
