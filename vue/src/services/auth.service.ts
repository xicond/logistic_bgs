import { api, applyRefreshedSession } from './api'
import type { ApiResponse, User, LoginResponseData } from '@/types/auth'

export interface LoginPayload {
  username: string
  password?: string
  encrypted_password?: string
}

export interface UpdateProfilePayload {
  full_name?: string
}

export interface ChangePasswordPayload {
  old_password: string
  new_password: string
  confirm_password: string
}

export class AuthService {
  /**
   * Authenticate user with credentials (supports plaintext or asymmetric encrypted password)
   */
  async login(payload: LoginPayload): Promise<ApiResponse<LoginResponseData>> {
    const response = await api.post<ApiResponse<LoginResponseData>>('/api/v1/auth/login', payload)
    return response.data
  }

  /**
   * Extend active session by exchanging refresh token for a new token pair
   */
  async refreshToken(refreshToken: string): Promise<ApiResponse<LoginResponseData>> {
    const response = await api.post<ApiResponse<LoginResponseData>>('/api/v1/auth/refresh', {
      refresh_token: refreshToken,
    })
    if (response.data.success && response.data.data) {
      applyRefreshedSession(response.data.data)
    }
    return response.data
  }

  /**
   * Fetch profile details of authenticated caller
   */
  async getProfile(signal?: AbortSignal): Promise<ApiResponse<User>> {
    const response = await api.get<ApiResponse<User>>('/api/v1/auth/me', { signal })
    return response.data
  }

  /**
   * Update profile details (full_name)
   */
  async updateProfile(payload: UpdateProfilePayload): Promise<ApiResponse<User>> {
    const response = await api.patch<ApiResponse<User>>('/api/v1/auth/me', payload)
    return response.data
  }

  /**
   * Change password for authenticated caller
   */
  async changePassword(payload: ChangePasswordPayload): Promise<ApiResponse<null>> {
    const response = await api.post<ApiResponse<null>>('/api/v1/auth/change-password', payload)
    return response.data
  }

  /**
   * Revoke active session tokens (force success immediately without waiting or blocking)
   */
  async logout(accessToken?: string): Promise<ApiResponse<null>> {
    try {
      const response = await api.post<ApiResponse<null>>(
        '/api/v1/auth/logout',
        undefined,
        accessToken ? { headers: { Authorization: `Bearer ${accessToken}` } } : undefined
      )
      return response.data
    } catch {
      return { success: true, message: 'Logged out successfully', data: null }
    }
  }
}

export const authService = new AuthService()
