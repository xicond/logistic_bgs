export interface Permission {
  id: number
  resource: string
  action: string
  slug: string
  created_at?: string
}

export interface Role {
  id: number
  name: string
  description: string
  permissions?: Permission[]
}

export interface RoleRequest {
  name: string
  description?: string
  permission_ids?: number[]
}

export type CreateRoleDTO = RoleRequest
export type UpdateRoleDTO = RoleRequest

export interface RolePermission {
  role_id: number
  permission_id: number
  role?: Role
  permission?: Permission
  created_at: string
}

export interface UserRole {
  user_id: number
  role_id: number
  role?: Role
  created_at: string
}

export interface CreateRolePermissionDTO {
  role_id: number
  permission_id: number
}

export interface SyncRolePermissionsDTO {
  role_id: number
  permission_ids: number[]
}

export interface CreateUserRoleDTO {
  user_id: number
  role_id: number
}

export interface SyncUserRolesDTO {
  user_id: number
  role_ids: number[]
}

export interface UserItem {
  id: number
  username: string
  full_name: string
  role: string
  is_active: boolean
  roles: Role[]
  created_at: string
  updated_at: string
}

export interface UserRequest {
  username?: string
  password?: string
  full_name?: string
  role?: string
  is_active?: boolean
  role_ids?: number[]
}

export interface CreateUserPayload {
  username: string
  password: string
  full_name?: string
  role?: string
  is_active?: boolean
  role_ids?: number[]
}

export interface UpdateUserPayload {
  full_name?: string
  password?: string
  role?: string
  is_active?: boolean
  role_ids?: number[]
}

export interface UserPaginationResponse {
  total: number
  page: number
  limit: number
  items: UserItem[]
}
