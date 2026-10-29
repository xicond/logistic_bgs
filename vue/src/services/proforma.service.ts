import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type { ProformaFilter, ProformaResult } from '@/types/proforma'

export const proformaService = {
  /**
   * Generates a proforma invoice dataset from filtered cargo activities
   * mapped against client quotation routes and pricing items.
   */
  async generate(filter: ProformaFilter, signal?: AbortSignal, fetchOptions?: Record<string, any> | Omit<RequestInit, 'body' | 'signal' | 'headers' | 'method'>): Promise<ApiResponse<ProformaResult>> {
    const params = new URLSearchParams()
    if (filter.client_id) params.append('client_id', String(filter.client_id))
    if (filter.client_name) params.append('client_name', filter.client_name)
    if (filter.start_date) params.append('start_date', filter.start_date)
    if (filter.due_date) params.append('due_date', filter.due_date)
    if (filter.shipment) params.append('shipment', filter.shipment)
    if (filter.exchange_rate) params.append('exchange_rate', String(filter.exchange_rate))

    const response = await api.get<ApiResponse<ProformaResult>>(
      `/api/v1/proforma/generate?${params.toString()}`,
      { adapter: fetchOptions ? 'fetch' : undefined, signal, fetchOptions: (fetchOptions || {}) }
    )
    return response.data
  },

  /**
   * Downloads the generated proforma invoice report as an Excel (.xlsx) file.
   */
  async downloadReport(filter: ProformaFilter, signal?: AbortSignal): Promise<Blob> {
    const params = new URLSearchParams()
    if (filter.client_id) params.append('client_id', String(filter.client_id))
    if (filter.client_name) params.append('client_name', filter.client_name)
    if (filter.start_date) params.append('start_date', filter.start_date)
    if (filter.due_date) params.append('due_date', filter.due_date)
    if (filter.shipment) params.append('shipment', filter.shipment)
    if (filter.exchange_rate) params.append('exchange_rate', String(filter.exchange_rate))

    const response = await api.get(
      `/api/v1/proforma/report?${params.toString()}`,
      {
        responseType: 'blob',
        signal,
      }
    )
    return response.data
  },
}

