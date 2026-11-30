import { ref, watch, onMounted, onUnmounted } from 'vue'
import { useOnline } from '@vueuse/core'
import { ElNotification } from 'element-plus'
import { systemService } from '@/services/system.service'

export interface OfflineNotificationOptions {
  offlineTitle?: string
  offlineMessage?: string
  onlineTitle?: string
  onlineMessage?: string
  showOnlineNotice?: boolean
}

/**
 * Composable for managing offline/online state and notifications
 * utilizing @vueuse/core (useOnline) and Element Plus (ElNotification).
 */
export function useOfflineNotification(options: OfflineNotificationOptions = {}) {
  const {
    offlineTitle = 'Disconnected',
    offlineMessage = 'You are offline. Some features may be limited.',
    onlineTitle = 'Reconnected',
    onlineMessage = 'Internet connection is back.',
    showOnlineNotice = true,
  } = options

  const isOnline = useOnline()
  const isRealInternet = ref(true)
  let offlineNotificationHandle: ReturnType<typeof ElNotification> | null = null
  let wasOffline = false

  // Verifies real internet connectivity by pinging local API or public generate_204 endpoint
  const checkRealInternet = async (): Promise<boolean> => {
    if (!isOnline.value || (typeof navigator !== 'undefined' && !navigator.onLine)) {
      isRealInternet.value = false
      return false
    }

    if (typeof window === 'undefined' || typeof fetch === 'undefined') {
      return isOnline.value
    }

    // Try app ping first via systemService
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), 2000)

    try {
      await systemService.ping(controller.signal)
      clearTimeout(timer)
      return true
    } catch {
      clearTimeout(timer)
      // If systemService.ping fails or times out, fallback to Cloudflare 204
      if (typeof fetch !== 'undefined') {
        try {
          const cfController = new AbortController()
          const cfTimer = setTimeout(() => cfController.abort(), 1500)
          await fetch('https://cp.cloudflare.com/generate_204', {
            method: 'HEAD',
            mode: 'no-cors',
            cache: 'no-store',
            signal: cfController.signal,
          })
          clearTimeout(cfTimer)
          return true
        } catch {
          return false
        }
      }
      return false
    }
  }

  const showOfflineNotification = () => {
    if (!offlineNotificationHandle) {
      offlineNotificationHandle = ElNotification.warning({
        title: offlineTitle,
        message: offlineMessage,
        duration: 0, // Never dismiss automatically
        showClose: false, // Prevent manual dismissal until back online
        onClose: () => {
          offlineNotificationHandle = null
          // If dismissed externally while still offline, restore it immediately
          if (!isOnline.value || !isRealInternet.value) {
            setTimeout(() => {
              if (!isOnline.value || !isRealInternet.value) {
                showOfflineNotification()
              }
            }, 100)
          }
        },
      })
    }
  }

  // Manage notification based on online/offline state
  const handleNetworkChange = async () => {
    const online = isOnline.value && (typeof navigator === 'undefined' || navigator.onLine)
    console.log('[Network] Status check. useOnline:', isOnline.value, 'navigator.onLine:', typeof navigator !== 'undefined' ? navigator.onLine : 'N/A')

    if (!online) {
      isRealInternet.value = false
      wasOffline = true
      if (typeof document !== 'undefined') {
        document.body.classList.add('is-offline')
      }
      showOfflineNotification()
      return
    }

    const connected = await checkRealInternet()
    isRealInternet.value = connected
    console.log('[Network] Real connectivity result:', connected)

    if (typeof document !== 'undefined') {
      document.body.classList.toggle('is-offline', !connected)
    }

    if (!connected) {
      wasOffline = true
      showOfflineNotification()
    } else {
      // Reconnected
      if (offlineNotificationHandle) {
        offlineNotificationHandle.close()
        offlineNotificationHandle = null
      }

      if (wasOffline && showOnlineNotice) {
        ElNotification.success({
          title: onlineTitle,
          message: onlineMessage,
          duration: 3000,
        })
      }
      wasOffline = false
    }
  }

  const handleBrowserFocus = () => {
    if (typeof document !== 'undefined' && document.visibilityState === 'visible') {
      handleNetworkChange()
    }
  }

  // Watch network state reactively via @vueuse/core
  watch(
    isOnline,
    () => {
      handleNetworkChange()
    },
    { immediate: true }
  )

  onMounted(() => {
    if (typeof window !== 'undefined') {
      window.addEventListener('online', handleNetworkChange)
      window.addEventListener('offline', handleNetworkChange)
      window.addEventListener('focus', handleBrowserFocus)
      document.addEventListener('visibilitychange', handleBrowserFocus)
    }
  })

  onUnmounted(() => {
    if (typeof window !== 'undefined') {
      window.removeEventListener('online', handleNetworkChange)
      window.removeEventListener('offline', handleNetworkChange)
      window.removeEventListener('focus', handleBrowserFocus)
      document.removeEventListener('visibilitychange', handleBrowserFocus)
    }

    if (offlineNotificationHandle) {
      offlineNotificationHandle.close()
      offlineNotificationHandle = null
    }
  })

  return {
    isOnline,
    isRealInternet,
    checkRealInternet,
    handleNetworkChange,
  }
}
