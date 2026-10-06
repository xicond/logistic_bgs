import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { authService } from '@/services'
import axios from 'axios'
import type { User } from '@/types/auth'

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(
    JSON.parse(localStorage.getItem('user') || 'null')
  )
  const accessToken = ref<string | null>(localStorage.getItem('access_token'))
  const refreshToken = ref<string | null>(localStorage.getItem('refresh_token'))
  const loading = ref<boolean>(false)
  const error = ref<string | null>(null)

  const isAuthenticated = computed(() => !!accessToken.value)
  const permissions = computed<string[]>(() => user.value?.permissions || [])

  async function login(username: string, password: string): Promise<boolean> {
    loading.value = true
    error.value = null

    try {
      const response = await authService.login({
        username,
        password,
      })

      if (response.success && response.data) {
        const data = response.data
        if (data.permissions && !data.user.permissions) {
          data.user.permissions = data.permissions
        }
        accessToken.value = data.access_token
        refreshToken.value = data.refresh_token
        user.value = data.user

        localStorage.setItem('access_token', data.access_token)
        localStorage.setItem('refresh_token', data.refresh_token)
        localStorage.setItem('user', JSON.stringify(data.user))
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
        localStorage.setItem('user', JSON.stringify(response.data))
      }
    } catch (err) {
      if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
      console.error('Failed to fetch profile', err)
    }
  }

  async function logout(): Promise<void> {
    try {
      if (accessToken.value) {
        await authService.logout()
      }
    } catch (err) {
      console.error('Logout error on backend:', err)
    } finally {
      user.value = null
      accessToken.value = null
      refreshToken.value = null
      localStorage.removeItem('access_token')
      localStorage.removeItem('refresh_token')
      localStorage.removeItem('user')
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
    login,
    fetchProfile,
    logout,
  }
})
