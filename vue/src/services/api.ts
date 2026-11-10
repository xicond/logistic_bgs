import axios, { AxiosError, AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import type { ApiResponse, LoginResponseData } from '@/types/auth'
import { authStorage } from './authStorage'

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
    const accessToken = authStorage.getAccessToken()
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
  authStorage.clear()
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
  const mergedUser = authStorage.saveSession(resp)
  notifySessionUpdated({
    ...resp,
    user: mergedUser,
  })
}

// Single-flight refresh mutex to prevent duplicate concurrent refresh requests
let activeRefreshPromise: Promise<string | null> | null = null

export async function requestRefreshToken(): Promise<string | null> {
  if (activeRefreshPromise) {
    return activeRefreshPromise
  }

  const refreshToken = authStorage.getRefreshToken()
  if (!refreshToken) {
    return null
  }

  activeRefreshPromise = (async () => {
    try {
      const b = baseURL.replace(/\/+$/, '')
      const refreshEndpoint = b.endsWith('/api')
        ? `${b}/v1/auth/refresh`
        : `${baseURL}/api/v1/auth/refresh`

      const { data } = await axios.post<ApiResponse<LoginResponseData>>(
        refreshEndpoint,
        { refresh_token: refreshToken }
      )

      if (data.success && data.data?.access_token) {
        applyRefreshedSession(data.data)
        return data.data.access_token
      }
      return null
    } catch (err) {
      return null
    } finally {
      activeRefreshPromise = null
    }
  })()

  return activeRefreshPromise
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
      const isLogoutRequest = originalRequest?.url?.includes('/auth/logout')

      // If login request fails with 401/403, reject so the login form displays the validation error
      if (isLoginRequest) {
        return Promise.reject(error)
      }

      // If logout request fails with 401/403, do NOT refresh; clear session and resolve immediately
      if (isLogoutRequest) {
        clearSessionAndLogout()
        return Promise.resolve({ data: { success: true, message: 'Logged out successfully', data: null } } as AxiosResponse)
      }

      // If refresh request fails or request has already been retried, force logout immediately
      if (isRefreshRequest || originalRequest?._retry) {
        clearSessionAndLogout()
        return Promise.reject(error)
      }

      // If this is a normal request and hasn't been retried yet, attempt token refresh
      if (originalRequest && !originalRequest._retry) {
        originalRequest._retry = true

        // 1. Race condition check: Did another request or another tab ALREADY refresh the token?
        const requestAuthHeader = originalRequest.headers?.Authorization as string | undefined
        const requestToken = requestAuthHeader ? requestAuthHeader.replace(/^Bearer\s+/, '') : ''
        const latestToken = authStorage.getAccessToken()

        if (latestToken && requestToken && latestToken !== requestToken) {
          // Token in storage has already been refreshed by another concurrent request or tab!
          // Retry immediately with the new token without sending a duplicate /refresh request.
          if (originalRequest.headers) {
            originalRequest.headers.Authorization = `Bearer ${latestToken}`
          }
          return api(originalRequest)
        }

        // 2. Token has not been refreshed yet. Queue concurrent requests while refresh is in progress.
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

        isRefreshing = true

        const currentRefreshToken = authStorage.getRefreshToken()
        if (!currentRefreshToken) {
          clearSessionAndLogout()
          return Promise.reject(error)
        }

        try {
          const newAccessToken = await requestRefreshToken()

          if (newAccessToken) {
            if (originalRequest.headers) {
              originalRequest.headers.Authorization = `Bearer ${newAccessToken}`
            }
            processQueue(null, newAccessToken)
            return api(originalRequest)
          } else {
            throw new Error('Refresh failed: invalid response')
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
