export interface User {
  id: number
  username: string
  full_name: string
  role: string
  roles?: string[]
  permissions?: string[]
  menus?: string[]
}

export interface LoginResponseData {
  access_token: string
  // Optional: /login no longer returns refresh_token while migrating to WebAuthn remember-me
  refresh_token?: string
  token_type: string
  expires_in: number
  user: User
  roles?: string[]
  permissions?: string[]
  menus?: string[]
}

export interface PaginationMeta {
  page: number
  limit: number
  total: number
  total_pages: number
}

export interface ApiResponse<T = unknown> {
  success?: boolean
  status?: boolean
  message?: string
  data?: T
  pagination?: PaginationMeta
  errors?: string | string[] | Record<string, string[]> | null
}

export interface PingResponse {
  message: string
}
