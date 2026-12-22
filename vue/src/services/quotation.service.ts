import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type {
  Quotation,
  QuotationFilter,
  CreateQuotationDTO,
  UpdateQuotationDTO,
  ImportJobStatus,
  QuotationImportResult,
} from '@/types/quotation'

export const quotationService = {
  /**
   * Retrieves a paginated list of quotations with criteria and keyword filters.
   */
  async list(filter: QuotationFilter = {}, signal?: AbortSignal): Promise<ApiResponse<Quotation[]>> {
    const params = new URLSearchParams()
    if (filter.page) params.append('page', String(filter.page))
    if (filter.limit) params.append('limit', String(filter.limit))
    if (filter.search) params.append('search', filter.search)
    if (filter.client_id) params.append('client_id', String(filter.client_id))
    if (filter.shipping_method) params.append('shipping_method', filter.shipping_method)
    if (filter.commodity) params.append('commodity', filter.commodity)
    if (Array.isArray(filter.status)) {
      const cleaned = filter.status.map((s) => s.trim()).filter(Boolean)
      if (cleaned.length > 0) {
        cleaned.forEach((s) => params.append('status', s))
      }
    } else if (filter.status) {
      params.append('status', filter.status)
    }
    if (filter.origin_name) params.append('origin_name', filter.origin_name)
    if (filter.destination_name) params.append('destination_name', filter.destination_name)
    if (filter.carrier_code) params.append('carrier_code', filter.carrier_code)
    if (filter.sort_by) params.append('sort_by', filter.sort_by)
    if (filter.sort_order) params.append('sort_order', filter.sort_order)

    const response = await api.get<ApiResponse<Quotation[]>>(
      `/api/v1/quotations${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Retrieves a single quotation along with routes and pricing items by ID.
   */
  async get(id: number, signal?: AbortSignal): Promise<ApiResponse<Quotation>> {
    const response = await api.get<ApiResponse<Quotation>>(`/api/v1/quotations/${id}`, { signal })
    return response.data
  },

  /**
   * Creates a new quotation record.
   */
  async create(payload: CreateQuotationDTO): Promise<ApiResponse<Quotation>> {
    const response = await api.post<ApiResponse<Quotation>>('/api/v1/quotations', payload)
    return response.data
  },

  /**
   * Updates an existing quotation and synchronizes its routes and pricing items.
   */
  async update(id: number, payload: UpdateQuotationDTO): Promise<ApiResponse<Quotation>> {
    const response = await api.patch<ApiResponse<Quotation>>(`/api/v1/quotations/${id}`, payload)
    return response.data
  },

  /**
   * Soft-deletes a quotation by ID.
   */
  async delete(id: number): Promise<ApiResponse<{ quotation_id: number }>> {
    const response = await api.delete<ApiResponse<{ quotation_id: number }>>(`/api/v1/quotations/${id}`)
    return response.data
  },

  /**
   * Retrieves all quotations belonging to a specific client (1 to Many per client).
   */
  async listByClient(clientId: number, signal?: AbortSignal): Promise<ApiResponse<Quotation[]>> {
    const response = await api.get<ApiResponse<Quotation[]>>(`/api/v1/quotations/client/${clientId}`, { signal })
    return response.data
  },

  /**
   * Initiates background PDF quotation import and returns job_id and sse_url.
   */
  async startImportPdf(file: File, clientId?: number): Promise<{ job_id: string; sse_url: string }> {
    const formData = new FormData()
    formData.append('file', file)
    if (clientId) {
      formData.append('client_id', String(clientId))
    }
    const response = await api.post<{ status: boolean; message: string; data: { job_id: string; sse_url: string } }>(
      '/api/v1/quotations/import-pdf',
      formData,
      {
        headers: {
          'Content-Type': 'multipart/form-data',
        },
      }
    )
    const locHeader = response.headers?.['location']
    const sseUrl = locHeader || response.data?.data?.sse_url || `/api/v1/quotations/import-progress/${response.data?.data?.job_id}`
    return {
      job_id: response.data?.data?.job_id,
      sse_url: sseUrl,
    }
  },

  /**
   * Retrieves active/pending PDF import background jobs.
   */
  async listImportJobs(signal?: AbortSignal): Promise<ApiResponse<ImportJobStatus[]>> {
    const response = await api.get<ApiResponse<ImportJobStatus[]>>('/api/v1/quotations/import-jobs', { signal })
    return response.data
  },

  /**
   * Imports a quotation PDF file.
   */
  async importPdf(file: File, clientId?: number): Promise<{ job_id: string; sse_url: string }> {
    return this.startImportPdf(file, clientId)
  },

  /**
   * Removes/cancels a job from Redis active jobs list.
   */
  async deleteImportJob(jobId: string): Promise<ApiResponse<{ job_id: string }>> {
    const response = await api.delete<ApiResponse<{ job_id: string }>>(`/api/v1/quotations/import-jobs/${jobId}`)
    return response.data
  },

  /**
   * Downloads the standard Quotation Excel template (.xlsx) with default sample values.
   */
  async downloadTemplate(signal?: AbortSignal): Promise<Blob> {
    const response = await api.get('/api/v1/quotations/xls-template', {
      responseType: 'blob',
      signal,
    })
    return response.data
  },

  /**
   * Exports a specific quotation along with all its routes and pricing items into an Excel file (.xlsx).
   */
  async exportExcel(id: number, signal?: AbortSignal): Promise<Blob> {
    const response = await api.get(`/api/v1/quotations/${id}/xlxs`, {
      responseType: 'blob',
      signal,
    })
    return response.data
  },

  /**
   * Uploads and imports quotations from up to 3 Excel workbooks (.xlsx or .xls).
   */
  async importExcel(files: File | File[], signal?: AbortSignal): Promise<ApiResponse<QuotationImportResult>> {
    const formData = new FormData()
    if (Array.isArray(files)) {
      files.forEach((f) => formData.append('files', f))
    } else {
      formData.append('files', files)
      formData.append('file', files)
    }

    const response = await api.put<ApiResponse<QuotationImportResult>>(
      '/api/v1/quotations/xls',
      formData,
      {
        headers: {
          'Content-Type': 'multipart/form-data',
        },
        signal,
      }
    )
    return response.data
  },
}

