import axios, { AxiosError, InternalAxiosRequestConfig } from 'axios'
import type { ApiResponse, LoginResponseData, User } from '@/types/auth'

const baseURL = import.meta.env.VITE_API_BASE_URL || ''

export const APP_VERSION = typeof __APP_VERSION__ !== 'undefined' ? __APP_VERSION__ : '1.0.0'

export const api = axios.create({
  baseURL,
  timeout: 15000,
  headers: {
    'Content-Type': 'application/json',
    'X-Client-Version': APP_VERSION,
  },
})

// Request interceptor: attach access token, client version, and normalize base path
api.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    const accessToken = localStorage.getItem('access_token')
    if (config.headers) {
      config.headers['X-Client-Version'] = APP_VERSION
      if (accessToken) {
        config.headers.Authorization = `Bearer ${accessToken}`
      }
    }

    // If baseURL already ends with /api, strip redundant leading /api from url
    if (config.url && config.baseURL) {
      const b = config.baseURL.replace(/\/+$/, '')
      if (b.endsWith('/api') && config.url.startsWith('/api/')) {
        config.url = config.url.replace(/^\/api/, '')
      }
    }

    return config
  },
  (error) => Promise.reject(error)
)

export const clearSessionAndLogout = () => {
  localStorage.removeItem('access_token')
  localStorage.removeItem('refresh_token')
  localStorage.removeItem('user')
  if (typeof window !== 'undefined' && window.location.pathname !== '/login') {
    window.location.href = '/login'
  }
}

type SessionUpdateListener = (data: LoginResponseData) => void
const sessionListeners: SessionUpdateListener[] = []

export const onSessionUpdated = (listener: SessionUpdateListener) => {
  sessionListeners.push(listener)
  return () => {
    const idx = sessionListeners.indexOf(listener)
    if (idx !== -1) sessionListeners.splice(idx, 1)
  }
}

export const notifySessionUpdated = (data: LoginResponseData) => {
  for (const listener of sessionListeners) {
    try {
      listener(data)
    } catch (e) {
      console.error('Session update listener error:', e)
    }
  }
}

export const applyRefreshedSession = (resp: LoginResponseData) => {
  if (resp.access_token) {
    localStorage.setItem('access_token', resp.access_token)
  }
  if (resp.refresh_token) {
    localStorage.setItem('refresh_token', resp.refresh_token)
  }

  // Merge user, roles, permissions, menus
  const existingUserStr = localStorage.getItem('user')
  const existingUser: Partial<User> = existingUserStr ? JSON.parse(existingUserStr) : {}

  const mergedUser: User = {
    id: resp.user?.id ?? existingUser.id ?? 0,
    username: resp.user?.username ?? existingUser.username ?? '',
    full_name: resp.user?.full_name ?? existingUser.full_name ?? '',
    role: resp.user?.role ?? existingUser.role ?? '',
    roles: resp.user?.roles ?? resp.roles ?? existingUser.roles ?? (existingUser.role ? [existingUser.role] : []),
    permissions: resp.user?.permissions ?? resp.permissions ?? existingUser.permissions ?? [],
    menus: resp.user?.menus ?? resp.menus ?? existingUser.menus ?? [],
  }

  localStorage.setItem('user', JSON.stringify(mergedUser))
  notifySessionUpdated({
    ...resp,
    user: mergedUser,
  })
}

// Response interceptor: handle token refresh or logout on 401 / 403
let isRefreshing = false
let failedQueue: Array<{
  resolve: (value?: unknown) => void
  reject: (reason?: unknown) => void
}> = []

const processQueue = (error: unknown, token: string | null = null) => {
  failedQueue.forEach((promise) => {
    if (error) {
      promise.reject(error)
    } else {
      promise.resolve(token)
    }
  })
  failedQueue = []
}

api.interceptors.response.use(
  (response) => response,
  async (error: AxiosError<ApiResponse>) => {
    const originalRequest = error.config as (InternalAxiosRequestConfig & { _retry?: boolean }) | undefined
    const status = error.response?.status

    // Check if error is 401 Unauthorized or 403 Forbidden
    if (status === 401 || status === 403) {
      const isLoginRequest = originalRequest?.url?.includes('/auth/login')
      const isRefreshRequest = originalRequest?.url?.includes('/auth/refresh')

      // If login request fails with 401/403, reject so the login form displays the validation error
      if (isLoginRequest) {
        return Promise.reject(error)
      }

      // If refresh request fails or request has already been retried, force logout immediately
      if (isRefreshRequest || originalRequest?._retry) {
        clearSessionAndLogout()
        return Promise.reject(error)
      }

      // If this is a normal request and hasn't been retried yet, attempt token refresh
      if (originalRequest && !originalRequest._retry) {
        if (isRefreshing) {
          return new Promise((resolve, reject) => {
            failedQueue.push({ resolve, reject })
          })
            .then((token) => {
              if (originalRequest.headers) {
                originalRequest.headers.Authorization = `Bearer ${token}`
              }
              return api(originalRequest)
            })
            .catch((err) => Promise.reject(err))
        }

        originalRequest._retry = true
        isRefreshing = true

        const refreshToken = localStorage.getItem('refresh_token')
        if (!refreshToken) {
          clearSessionAndLogout()
          return Promise.reject(error)
        }

        try {
          const b = baseURL.replace(/\/+$/, '')
          const refreshEndpoint = b.endsWith('/api')
            ? `${b}/v1/auth/refresh`
            : `${baseURL}/api/v1/auth/refresh`

          const { data } = await axios.post<ApiResponse<LoginResponseData>>(
            refreshEndpoint,
            { refresh_token: refreshToken }
          )

          if (data.success && data.data) {
            const resp = data.data
            const newAccessToken = resp.access_token

            applyRefreshedSession(resp)

            if (originalRequest.headers) {
              originalRequest.headers.Authorization = `Bearer ${newAccessToken}`
            }

            processQueue(null, newAccessToken)
            return api(originalRequest)
          } else {
            throw new Error('Refresh failed')
          }
        } catch (refreshErr) {
          processQueue(refreshErr, null)
          clearSessionAndLogout()
          return Promise.reject(refreshErr)
        } finally {
          isRefreshing = false
        }
      }

      // Fallback for any other 401/403 condition
      clearSessionAndLogout()
    }

    return Promise.reject(error)
  }
)
