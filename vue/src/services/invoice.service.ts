import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type {
  Invoice,
  GenerateInvoiceRequest,
  InvoiceFilter,
  InvoicePagination,
} from '@/types/invoice'

export const invoiceService = {
  /**
   * Generates and freezes a new invoice from selected activities and calculated proforma pricing.
   */
  async generateFromProforma(
    payload: GenerateInvoiceRequest,
    signal?: AbortSignal
  ): Promise<ApiResponse<Invoice>> {
    const response = await api.post<ApiResponse<Invoice>>('/api/v1/invoices', payload, { signal })
    return response.data
  },

  /**
   * Retrieves paginated invoices with optional search filtering.
   */
  async getInvoices(
    filter: InvoiceFilter,
    signal?: AbortSignal
  ): Promise<ApiResponse<InvoicePagination>> {
    const params = new URLSearchParams()
    if (filter.page) params.append('page', String(filter.page))
    if (filter.limit) params.append('limit', String(filter.limit))
    if (filter.invoice_number) params.append('invoice_number', filter.invoice_number)
    if (filter.client_name) params.append('client_name', filter.client_name)
    if (filter.bill_to) params.append('bill_to', filter.bill_to)
    if (filter.period) params.append('period', filter.period)
    if (filter.start_date) params.append('start_date', filter.start_date)
    if (filter.due_date) params.append('due_date', filter.due_date)
    if (filter.sort_by) params.append('sort_by', filter.sort_by)
    if (filter.sort_order) params.append('sort_order', filter.sort_order)

    const response = await api.get<ApiResponse<InvoicePagination>>(
      `/api/v1/invoices?${params.toString()}`,
      { signal }
    )
    return response.data
  },

  /**
   * Retrieves a single invoice by its primary key with all frozen itemized details.
   */
  async getInvoiceById(id: number, signal?: AbortSignal): Promise<ApiResponse<Invoice>> {
    const response = await api.get<ApiResponse<Invoice>>(`/api/v1/invoices/${id}`, { signal })
    return response.data
  },

  /**
   * Soft deletes an invoice and its itemized details.
   */
  async deleteInvoice(id: number, signal?: AbortSignal): Promise<ApiResponse<void>> {
    const response = await api.delete<ApiResponse<void>>(`/api/v1/invoices/${id}`, { signal })
    return response.data
  },
}
