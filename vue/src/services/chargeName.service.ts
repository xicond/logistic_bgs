import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type { ChargeName } from '@/types/chargeName'

export const chargeNameService = {
  /**
   * Retrieves list of charge names for dropdown lookups.
   */
  async list(search?: string, signal?: AbortSignal): Promise<ApiResponse<ChargeName[]>> {
    const params = new URLSearchParams()
    if (search) params.append('search', search)

    const response = await api.get<ApiResponse<ChargeName[]>>(
      `/api/v1/charge-names${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Creates a new charge name record.
   */
  async create(nama: string): Promise<ApiResponse<ChargeName>> {
    const response = await api.post<ApiResponse<ChargeName>>('/api/v1/charge-names', { nama })
    return response.data
  },
}
