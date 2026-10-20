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
  refresh_token: string
  token_type: string
  expires_in: number
  user: User
  roles?: string[]
  permissions?: string[]
  menus?: string[]
}

export interface ApiResponse<T = unknown> {
  success?: boolean
  status?: boolean
  message?: string
  data?: T
  errors?: string | string[] | Record<string, string[]> | null
}

export interface PingResponse {
  message: string
}
