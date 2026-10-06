import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type {
  UserItem,
  CreateUserPayload,
  UpdateUserPayload,
  UserPaginationResponse,
} from '@/types/rbac'

export const userService = {
  /**
   * Retrieves a paginated list of users with search and role filters.
   */
  async list(
    page: number = 1,
    limit: number = 10,
    search?: string,
    role?: string,
    signal?: AbortSignal
  ): Promise<ApiResponse<UserPaginationResponse>> {
    const params = new URLSearchParams()
    if (page) params.append('page', String(page))
    if (limit) params.append('limit', String(limit))
    if (search) params.append('search', search)
    if (role) params.append('role', role)

    const response = await api.get<ApiResponse<UserPaginationResponse>>(
      `/api/v1/users${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Retrieves a single user by primary key ID.
   */
  async get(id: number, signal?: AbortSignal): Promise<ApiResponse<UserItem>> {
    const response = await api.get<ApiResponse<UserItem>>(`/api/v1/users/${id}`, { signal })
    return response.data
  },

  /**
   * Creates a new user record with optional role assignments.
   */
  async create(payload: CreateUserPayload): Promise<ApiResponse<UserItem>> {
    const response = await api.post<ApiResponse<UserItem>>('/api/v1/users', payload)
    return response.data
  },

  /**
   * Selectively updates an existing user by ID.
   */
  async update(id: number, payload: UpdateUserPayload): Promise<ApiResponse<UserItem>> {
    const response = await api.patch<ApiResponse<UserItem>>(`/api/v1/users/${id}`, payload)
    return response.data
  },

  /**
   * Soft-deletes a user record by ID.
   */
  async delete(id: number): Promise<ApiResponse<null>> {
    const response = await api.delete<ApiResponse<null>>(`/api/v1/users/${id}`)
    return response.data
  },

  /**
   * Synchronizes roles assigned to a user.
   */
  async assignRoles(id: number, roleIDs: number[]): Promise<ApiResponse<UserItem>> {
    const response = await api.post<ApiResponse<UserItem>>(`/api/v1/users/${id}/roles`, {
      role_ids: roleIDs,
    })
    return response.data
  },
}
