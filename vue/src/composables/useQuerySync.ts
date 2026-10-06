import { useRoute, useRouter } from 'vue-router'

export function useQuerySync() {
  const route = useRoute()
  const router = useRouter()

  function getQueryString(key: string, fallback = ''): string {
    const val = route.query[key]
    if (val === undefined || val === null || val === '') return fallback
    return Array.isArray(val) ? String(val[0] ?? '') : String(val)
  }

  function getQueryNumber(key: string, fallback?: number): number | undefined {
    const val = route.query[key]
    if (val === undefined || val === null || val === '') return fallback
    const raw = Array.isArray(val) ? val[0] : val
    const parsed = parseInt(String(raw), 10)
    return isNaN(parsed) ? fallback : parsed
  }

  function syncQuery(
    updates: Record<string, string | number | boolean | null | undefined>,
    defaults: Record<string, string | number | boolean | null | undefined> = {}
  ) {
    const nextQuery: Record<string, string> = {}

    // Preserve existing query params that are not part of this update set
    for (const [k, v] of Object.entries(route.query)) {
      if (!(k in updates) && v !== null && v !== undefined) {
        nextQuery[k] = Array.isArray(v) ? String(v[0] ?? '') : String(v)
      }
    }

    // Process updates
    for (const [key, val] of Object.entries(updates)) {
      const defaultVal = defaults[key]
      if (
        val === undefined ||
        val === null ||
        val === '' ||
        (defaultVal !== undefined && String(val) === String(defaultVal))
      ) {
        delete nextQuery[key]
      } else {
        nextQuery[key] = String(val)
      }
    }

    // Check if query effectively changed
    const currentKeys = Object.keys(route.query)
    const nextKeys = Object.keys(nextQuery)
    let isDifferent = currentKeys.length !== nextKeys.length
    if (!isDifferent) {
      for (const k of nextKeys) {
        if (String(route.query[k] ?? '') !== String(nextQuery[k] ?? '')) {
          isDifferent = true
          break
        }
      }
    }

    if (isDifferent) {
      router.replace({ query: nextQuery }).catch(() => {})
    }
  }

  return {
    route,
    router,
    syncQuery,
    getQueryString,
    getQueryNumber,
  }
}
