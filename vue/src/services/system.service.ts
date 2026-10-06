import { api } from './api'
import type { PingResponse } from '@/types/auth'

export class SystemService {
  /**
   * Health probe checking the API gateway
   */
  async ping(signal?: AbortSignal): Promise<PingResponse> {
    const response = await api.get<PingResponse>('/ping', { signal })
    return response.data
  }
}

export const systemService = new SystemService()
