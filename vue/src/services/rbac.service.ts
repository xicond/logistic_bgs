import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type {
  Role,
  CreateRoleDTO,
  UpdateRoleDTO,
  Permission,
  RolePermission,
  UserRole,
  CreateRolePermissionDTO,
  SyncRolePermissionsDTO,
  CreateUserRoleDTO,
  SyncUserRolesDTO,
} from '@/types/rbac'

export const rbacService = {
  /**
   * Retrieves all available system roles.
   */
  async listRoles(signal?: AbortSignal): Promise<ApiResponse<Role[]>> {
    const response = await api.get<ApiResponse<Role[]>>('/api/v1/roles', { signal })
    return response.data
  },

  /**
   * Creates a new role with optional permission assignments.
   */
  async createRole(payload: CreateRoleDTO): Promise<ApiResponse<Role>> {
    const response = await api.post<ApiResponse<Role>>('/api/v1/roles', payload)
    return response.data
  },

  /**
   * Updates an existing role and optionally synchronizes permissions.
   */
  async updateRole(roleId: number, payload: UpdateRoleDTO): Promise<ApiResponse<Role>> {
    const response = await api.put<ApiResponse<Role>>(`/api/v1/roles/${roleId}`, payload)
    return response.data
  },

  /**
   * Deletes a role (Admin role is protected).
   */
  async deleteRole(roleId: number): Promise<ApiResponse<{ id: number; message: string }>> {
    const response = await api.delete<ApiResponse<{ id: number; message: string }>>(`/api/v1/roles/${roleId}`)
    return response.data
  },

  /**
   * Retrieves all registered system permissions.
   */
  async listPermissions(signal?: AbortSignal): Promise<ApiResponse<Permission[]>> {
    const response = await api.get<ApiResponse<Permission[]>>('/api/v1/permissions', { signal })
    return response.data
  },

  /**
   * Retrieves all role-permission associations with optional filtering.
   */
  async listRolePermissions(roleId?: number, permissionId?: number, signal?: AbortSignal): Promise<ApiResponse<RolePermission[]>> {
    const params = new URLSearchParams()
    if (roleId) params.append('role_id', String(roleId))
    if (permissionId) params.append('permission_id', String(permissionId))

    const response = await api.get<ApiResponse<RolePermission[]>>(
      `/api/v1/role-permissions${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Assigns a single permission to a role.
   */
  async assignRolePermission(payload: CreateRolePermissionDTO): Promise<ApiResponse<RolePermission>> {
    const response = await api.post<ApiResponse<RolePermission>>('/api/v1/role-permissions', payload)
    return response.data
  },

  /**
   * Atomically synchronizes permissions for a role (replaces existing).
   */
  async syncRolePermissions(payload: SyncRolePermissionsDTO): Promise<ApiResponse<{ role_id: number; permissions_count: number }>> {
    const response = await api.post<ApiResponse<{ role_id: number; permissions_count: number }>>(
      '/api/v1/role-permissions/sync',
      payload
    )
    return response.data
  },

  /**
   * Removes a specific permission assignment from a role.
   */
  async deleteRolePermission(roleId: number, permissionId: number): Promise<ApiResponse<{ role_id: number; permission_id: number }>> {
    const response = await api.delete<ApiResponse<{ role_id: number; permission_id: number }>>(
      `/api/v1/role-permissions/${roleId}/${permissionId}`
    )
    return response.data
  },

  /**
   * Retrieves user-role mappings with optional filtering.
   */
  async listUserRoles(userId?: number, roleId?: number, signal?: AbortSignal): Promise<ApiResponse<UserRole[]>> {
    const params = new URLSearchParams()
    if (userId) params.append('user_id', String(userId))
    if (roleId) params.append('role_id', String(roleId))

    const response = await api.get<ApiResponse<UserRole[]>>(
      `/api/v1/user-roles${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Assigns a single role to a user.
   */
  async assignUserRole(payload: CreateUserRoleDTO): Promise<ApiResponse<UserRole>> {
    const response = await api.post<ApiResponse<UserRole>>('/api/v1/user-roles', payload)
    return response.data
  },

  /**
   * Atomically synchronizes roles assigned to a user (replaces existing).
   */
  async syncUserRoles(payload: SyncUserRolesDTO): Promise<ApiResponse<{ user_id: number; roles_count: number }>> {
    const response = await api.post<ApiResponse<{ user_id: number; roles_count: number }>>(
      '/api/v1/user-roles/sync',
      payload
    )
    return response.data
  },

  /**
   * Removes a specific role assignment from a user.
   */
  async deleteUserRole(userId: number, roleId: number): Promise<ApiResponse<{ user_id: number; role_id: number }>> {
    const response = await api.delete<ApiResponse<{ user_id: number; role_id: number }>>(
      `/api/v1/user-roles/${userId}/${roleId}`
    )
    return response.data
  },
}
