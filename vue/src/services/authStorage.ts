import type { LoginResponseData, User } from '@/types/auth'

export const AUTH_KEYS = {
  ACCESS_TOKEN: 'access_token',
  REFRESH_TOKEN: 'refresh_token',
  USER: 'user',
} as const

const MAX_ACCESS_TOKEN_TTL_SECONDS = 24 * 60 * 60 + 60 // 24h (+60s tolerance)

function parseJwtPayload(token: string): { iat?: number; exp?: number } | null {
  try {
    const parts = token.split('.')
    if (parts.length !== 3 || !parts[1]) return null
    const base64 = parts[1].replace(/-/g, '+').replace(/_/g, '/')
    const padded = base64 + '='.repeat((4 - (base64.length % 4)) % 4)
    const decoded = atob(padded)
    return JSON.parse(decoded) as { iat?: number; exp?: number }
  } catch {
    return null
  }
}

function isLegacyOrExpiredAccessToken(token: string): boolean {
  const payload = parseJwtPayload(token)
  if (!payload || typeof payload.exp !== 'number') return true
  const nowSec = Math.floor(Date.now() / 1000)
  if (nowSec >= payload.exp) return true
  // Detect old 12.5-day (300h) tokens or any token with TTL > 24h
  if (typeof payload.iat === 'number' && payload.exp - payload.iat > MAX_ACCESS_TOKEN_TTL_SECONDS) {
    return true
  }
  return false
}

export const authStorage = {
  getAccessToken(): string | null {
    if (typeof window === 'undefined') return null
    try {
      const token = localStorage.getItem(AUTH_KEYS.ACCESS_TOKEN)
      if (!token) return null
      if (isLegacyOrExpiredAccessToken(token)) {
        this.clear()
        return null
      }
      return token
    } catch {
      return null
    }
  },

  getRefreshToken(): string | null {
    if (typeof window === 'undefined') return null
    try {
      return localStorage.getItem(AUTH_KEYS.REFRESH_TOKEN)
    } catch {
      return null
    }
  },

  getUser(): User | null {
    if (typeof window === 'undefined') return null
    try {
      const raw = localStorage.getItem(AUTH_KEYS.USER)
      return raw ? JSON.parse(raw) : null
    } catch {
      return null
    }
  },

  removeRefreshToken(): void {
    if (typeof window === 'undefined') return
    try {
      localStorage.removeItem(AUTH_KEYS.REFRESH_TOKEN)
    } catch {
      // Ignore storage errors
    }
  },

  setTokens(accessToken?: string | null, refreshToken?: string | null): void {
    if (typeof window === 'undefined') return
    try {
      if (accessToken !== undefined) {
        if (accessToken) {
          localStorage.setItem(AUTH_KEYS.ACCESS_TOKEN, accessToken)
        } else {
          localStorage.removeItem(AUTH_KEYS.ACCESS_TOKEN)
        }
      }
      if (refreshToken !== undefined) {
        if (refreshToken) {
          localStorage.setItem(AUTH_KEYS.REFRESH_TOKEN, refreshToken)
        } else {
          localStorage.removeItem(AUTH_KEYS.REFRESH_TOKEN)
        }
      }
    } catch (e) {
      console.warn('Failed to persist auth tokens in localStorage', e)
    }
  },

  setUser(user: User | null): void {
    if (typeof window === 'undefined') return
    try {
      if (user) {
        localStorage.setItem(AUTH_KEYS.USER, JSON.stringify(user))
      } else {
        localStorage.removeItem(AUTH_KEYS.USER)
      }
    } catch (e) {
      console.warn('Failed to persist auth user in localStorage', e)
    }
  },

  saveSession(data: LoginResponseData): User {
    // Force remove refresh_token from localStorage during login/session save
    this.setTokens(data.access_token, null)
    this.removeRefreshToken()

    const existingUser = this.getUser() || ({} as Partial<User>)
    const mergedUser: User = {
      id: data.user?.id ?? existingUser.id ?? 0,
      username: data.user?.username ?? existingUser.username ?? '',
      full_name: data.user?.full_name ?? existingUser.full_name ?? '',
      role: data.user?.role ?? existingUser.role ?? '',
      roles:
        data.user?.roles ??
        data.roles ??
        existingUser.roles ??
        (existingUser.role ? [existingUser.role] : []),
      permissions:
        data.user?.permissions ??
        data.permissions ??
        existingUser.permissions ??
        [],
      menus: data.user?.menus ?? data.menus ?? existingUser.menus ?? [],
    }

    this.setUser(mergedUser)
    return mergedUser
  },

  clear(): void {
    if (typeof window === 'undefined') return
    try {
      localStorage.removeItem(AUTH_KEYS.ACCESS_TOKEN)
      localStorage.removeItem(AUTH_KEYS.REFRESH_TOKEN)
      localStorage.removeItem(AUTH_KEYS.USER)
      localStorage.removeItem('token') // Clean up any obsolete token key
    } catch (e) {
      console.warn('Failed to clear auth from localStorage', e)
    }
  },

  onStorageChange(callback: (event: StorageEvent) => void): () => void {
    if (typeof window === 'undefined') return () => {}
    window.addEventListener('storage', callback)
    return () => window.removeEventListener('storage', callback)
  },
}
