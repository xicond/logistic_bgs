import type { LoginResponseData, User } from '@/types/auth'

export const AUTH_KEYS = {
  ACCESS_TOKEN: 'access_token',
  REFRESH_TOKEN: 'refresh_token',
  USER: 'user',
} as const

export const authStorage = {
  getAccessToken(): string | null {
    if (typeof window === 'undefined') return null
    try {
      return localStorage.getItem(AUTH_KEYS.ACCESS_TOKEN)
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
    this.setTokens(data.access_token, data.refresh_token)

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
