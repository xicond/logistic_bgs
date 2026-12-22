import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { authService } from '@/services'
import { authStorage } from '@/services/authStorage'
import { onSessionUpdated, requestRefreshToken } from '@/services/api'
import axios from 'axios'
import type { User, LoginResponseData } from '@/types/auth'

export const useAuthStore = defineStore('auth', () => {
  // Force purge any stale refresh_token from localStorage on store init
  authStorage.removeRefreshToken()

  const user = ref<User | null>(authStorage.getUser())
  const accessToken = ref<string | null>(authStorage.getAccessToken())
  const refreshToken = ref<string | null>(null)
  const loading = ref<boolean>(false)
  const error = ref<string | null>(null)

  const isAuthenticated = computed(() => !!accessToken.value)
  const permissions = computed<string[]>(() => user.value?.permissions || [])
  const roles = computed<string[]>(() => {
    const list = user.value?.roles || []
    if (list.length === 0 && user.value?.role) {
      return [user.value.role]
    }
    return list
  })
  const menus = computed<string[]>(() => user.value?.menus || [])

  function updateSession(data: LoginResponseData) {
    if (data.access_token) {
      accessToken.value = data.access_token
    }
    refreshToken.value = null
    authStorage.removeRefreshToken()
    const mergedUser = authStorage.saveSession(data)
    user.value = mergedUser
  }

  function syncFromStorage() {
    accessToken.value = authStorage.getAccessToken()
    authStorage.removeRefreshToken()
    refreshToken.value = null
    user.value = authStorage.getUser()
  }

  // Multi-tab synchronization: reactive state automatically stays in sync when another tab modifies tokens/session
  if (typeof window !== 'undefined') {
    authStorage.onStorageChange((e) => {
      if (
        e.key === 'access_token' ||
        e.key === 'refresh_token' ||
        e.key === 'user' ||
        e.key === null
      ) {
        syncFromStorage()
        // If logged out from another tab and we are on a protected route, redirect to /login
        if (!accessToken.value && window.location.pathname !== '/login') {
          window.location.href = '/login'
        }
      }
    })
  }

  // Subscribe to token refresh events emitted by api.ts interceptor
  onSessionUpdated((data) => {
    if (data.access_token) {
      accessToken.value = data.access_token
    }
    if (data.refresh_token) {
      refreshToken.value = data.refresh_token
    }
    if (data.user) {
      user.value = data.user
    }
  })

  async function login(username: string, password: string): Promise<boolean> {
    loading.value = true
    error.value = null

    try {
      const response = await authService.login({
        username,
        password,
      })

      if (response.success && response.data) {
        updateSession(response.data)
        return true
      } else {
        error.value = response.message || 'Login failed'
        return false
      }
    } catch (err: unknown) {
      if (axios.isAxiosError(err) && err.response?.data?.message) {
        error.value = err.response.data.message
      } else if (err instanceof Error) {
        error.value = err.message
      } else {
        error.value = 'Network error during login'
      }
      return false
    } finally {
      loading.value = false
    }
  }

  async function refreshSession(): Promise<boolean> {
    const currentRefreshToken = refreshToken.value || authStorage.getRefreshToken()
    if (!currentRefreshToken) return false

    // Single-flight refresh mutex shared between interceptors and store actions
    const newAccessToken = await requestRefreshToken()
    if (newAccessToken) {
      accessToken.value = newAccessToken
      refreshToken.value = authStorage.getRefreshToken()
      user.value = authStorage.getUser()
      return true
    }
    return false
  }

  let profileAbortController: AbortController | null = null

  async function fetchProfile(): Promise<void> {
    if (!accessToken.value) return

    if (profileAbortController) {
      profileAbortController.abort()
    }
    profileAbortController = new AbortController()

    try {
      const response = await authService.getProfile(profileAbortController.signal)
      if (response.success && response.data) {
        user.value = response.data
        authStorage.setUser(response.data)
      }
    } catch (err) {
      if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
      console.error('Failed to fetch profile', err)
    }
  }

  async function logout(): Promise<void> {
    const token = accessToken.value

    // 1. Immediately wipe local credentials & reactive state synchronously
    user.value = null
    accessToken.value = null
    refreshToken.value = null
    authStorage.clear()

    // 2. Notify backend in background (fire-and-forget, non-blocking)
    if (token) {
      authService.logout(token).catch(() => { })
    }
  }

  return {
    user,
    accessToken,
    refreshToken,
    loading,
    error,
    isAuthenticated,
    permissions,
    roles,
    menus,
    login,
    updateSession,
    refreshSession,
    syncFromStorage,
    fetchProfile,
    logout,
  }
})
