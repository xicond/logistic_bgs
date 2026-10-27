import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type { Commodity } from '@/types/commodity'

export const commodityService = {
  /**
   * Retrieves list of commodities for dropdown lookups.
   */
  async list(search?: string, signal?: AbortSignal): Promise<ApiResponse<Commodity[]>> {
    const params = new URLSearchParams()
    if (search) params.append('search', search)

    const response = await api.get<ApiResponse<Commodity[]>>(
      `/api/v1/commodities${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },
}
