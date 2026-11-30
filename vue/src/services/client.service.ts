import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type {
  Client,
  ClientFilter,
  ClientReferenceFilter,
  ClientReferenceItem,
  CreateClientDTO,
  UpdateClientDTO,
} from '@/types/client'

export const clientService = {
  /**
   * Retrieves a paginated list of clients with optional search term and kurs filtering.
   */
  async list(filter: ClientFilter = {}, signal?: AbortSignal): Promise<ApiResponse<Client[]>> {
    const params = new URLSearchParams()
    if (filter.page) params.append('page', String(filter.page))
    if (filter.limit) params.append('limit', String(filter.limit))
    if (filter.search) params.append('search', filter.search)
    if (filter.kurs) params.append('kurs', filter.kurs)

    const response = await api.get<ApiResponse<Client[]>>(
      `/api/v1/clients${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Retrieves lightweight client reference list for dropdowns and autocompletes with pagination.
   */
  async listReference(
    filter: ClientReferenceFilter = {},
    signal?: AbortSignal
  ): Promise<ApiResponse<ClientReferenceItem[]>> {
    const params = new URLSearchParams()
    if (filter.client_id) params.append('client_id', String(filter.client_id))
    if (filter.nama) params.append('nama', filter.nama)
    if (filter.search && !filter.nama) params.append('nama', filter.search)
    if (filter.page) params.append('page', String(filter.page))
    if (filter.limit) params.append('limit', String(filter.limit))

    const response = await api.get<ApiResponse<ClientReferenceItem[]>>(
      `/api/v1/clients/list${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Retrieves a single client by primary key ID.
   */
  async get(id: number, signal?: AbortSignal): Promise<ApiResponse<Client>> {
    const response = await api.get<ApiResponse<Client>>(`/api/v1/clients/${id}`, { signal })
    return response.data
  },

  /**
   * Creates a new client record.
   */
  async create(payload: CreateClientDTO): Promise<ApiResponse<Client>> {
    const response = await api.post<ApiResponse<Client>>('/api/v1/clients', payload)
    return response.data
  },

  /**
   * Selectively updates an existing client by ID.
   */
  async update(id: number, payload: UpdateClientDTO): Promise<ApiResponse<Client>> {
    const response = await api.patch<ApiResponse<Client>>(`/api/v1/clients/${id}`, payload)
    return response.data
  },

  /**
   * Soft-deletes a client record by ID.
   */
  async delete(id: number): Promise<ApiResponse<{ client_id: number }>> {
    const response = await api.delete<ApiResponse<{ client_id: number }>>(`/api/v1/clients/${id}`)
    return response.data
  },

  /**
   * Seeds clients extracted from an uploaded Excel file or default dataset.
   */
  async seedFromExcel(file?: File): Promise<ApiResponse<{ seeded_count: number }>> {
    const formData = new FormData()
    if (file) {
      formData.append('file', file)
    }
    const response = await api.post<ApiResponse<{ seeded_count: number }>>(
      '/api/v1/clients/seed-from-excel',
      formData,
      {
        headers: {
          'Content-Type': 'multipart/form-data',
        },
      }
    )
    return response.data
  },
}

