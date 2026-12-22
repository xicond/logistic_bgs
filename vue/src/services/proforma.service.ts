import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type { BillToClientOption, ProformaFilter, ProformaResult } from '@/types/proforma'

export const proformaService = {
  async filterBillTo(startDate?: string, endDate?: string, signal?: AbortSignal): Promise<ApiResponse<string[]>> {
    const params = new URLSearchParams()
    if (startDate) params.append('start_date', startDate)
    if (endDate) params.append('end_date', endDate)

    const qs = params.toString()
    const response = await api.get<ApiResponse<string[]>>(
      `/api/v1/proforma/filter-billto${qs ? '?' + qs : ''}`,
      { signal }
    )
    return response.data
  },

  async filterClientsByBillTo(billTo1: string, startDate?: string, endDate?: string, signal?: AbortSignal): Promise<ApiResponse<BillToClientOption[]>> {
    const params = new URLSearchParams()
    params.append('bill_to_1', billTo1)
    if (startDate) params.append('start_date', startDate)
    if (endDate) params.append('end_date', endDate)

    const response = await api.get<ApiResponse<BillToClientOption[]>>(
      `/api/v1/proforma/filter-clients?${params.toString()}`,
      { signal }
    )
    return response.data
  },

  /**
   * Generates a proforma invoice dataset from filtered cargo activities
   * mapped against client quotation routes and pricing items.
   */
  async generate(filter: ProformaFilter, signal?: AbortSignal, fetchOptions?: Record<string, any> | Omit<RequestInit, 'body' | 'signal' | 'headers' | 'method'>): Promise<ApiResponse<ProformaResult>> {
    const params = new URLSearchParams()
    if (filter.client_id) params.append('client_id', String(filter.client_id))
    if (filter.client_name) params.append('client_name', filter.client_name)
    if (filter.bill_to_1) params.append('bill_to_1', filter.bill_to_1)
    if (filter.start_date) params.append('start_date', filter.start_date)
    if (filter.due_date) params.append('due_date', filter.due_date)
    if (filter.shipment) params.append('shipment', filter.shipment)
    if (filter.commodity && filter.commodity.length > 0) {
      filter.commodity.forEach((c) => {
        if (c && c.trim()) params.append('commodity', c.trim())
      })
    }
    if (filter.exchange_rate) params.append('exchange_rate', String(filter.exchange_rate))
    if (filter.invoice_status) params.append('invoice_status', filter.invoice_status)
    if (filter.view_mode) params.append('view_mode', filter.view_mode)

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
    if (filter.bill_to_1) params.append('bill_to_1', filter.bill_to_1)
    if (filter.start_date) params.append('start_date', filter.start_date)
    if (filter.due_date) params.append('due_date', filter.due_date)
    if (filter.shipment) params.append('shipment', filter.shipment)
    if (filter.commodity && filter.commodity.length > 0) {
      filter.commodity.forEach((c) => {
        if (c && c.trim()) params.append('commodity', c.trim())
      })
    }
    if (filter.exchange_rate) params.append('exchange_rate', String(filter.exchange_rate))
    if (filter.invoice_status) params.append('invoice_status', filter.invoice_status)
    if (filter.view_mode) params.append('view_mode', filter.view_mode)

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

