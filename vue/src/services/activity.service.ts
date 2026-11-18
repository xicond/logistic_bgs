import { api } from '@/services/api'
import type { ApiResponse } from '@/types/auth'
import type {
  Activity,
  ActivityFilter,
  ActivityPagination,
  CreateActivityDTO,
  UpdateActivityDTO,
  ActivityImportResult,
} from '@/types/activity'

export const activityService = {
  /**
   * Retrieves a paginated list of activities with granular filters:
   * client, instruction_no, or_number, start, due, from, to.
   */
  async list(filter: ActivityFilter = {}, signal?: AbortSignal): Promise<ApiResponse<ActivityPagination>> {
    const params = new URLSearchParams()
    if (filter.page) params.append('page', String(filter.page))
    if (filter.limit) params.append('limit', String(filter.limit))
    if (filter.client) params.append('client', filter.client)
    if (filter.instruction_no) params.append('instruction_no', filter.instruction_no)
    if (filter.or_number) params.append('or_number', filter.or_number)
    if (filter.start) params.append('start', filter.start)
    if (filter.due) params.append('due', filter.due)
    if (filter.from) params.append('from', filter.from)
    if (filter.to) params.append('to', filter.to)
    if (filter.sort_by) params.append('sort_by', filter.sort_by)
    if (filter.sort_order) params.append('sort_order', filter.sort_order)

    const response = await api.get<ApiResponse<ActivityPagination>>(
      `/api/v1/activities${params.toString() ? '?' + params.toString() : ''}`,
      { signal }
    )
    return response.data
  },

  /**
   * Retrieves a single activity record by ID.
   */
  async get(id: number, signal?: AbortSignal): Promise<ApiResponse<Activity>> {
    const response = await api.get<ApiResponse<Activity>>(`/api/v1/activities/${id}`, { signal })
    return response.data
  },

  /**
   * Creates a new activity record.
   */
  async create(payload: CreateActivityDTO): Promise<ApiResponse<Activity>> {
    const response = await api.post<ApiResponse<Activity>>('/api/v1/activities', payload)
    return response.data
  },

  /**
   * Updates an existing activity record.
   */
  async update(id: number, payload: UpdateActivityDTO): Promise<ApiResponse<Activity>> {
    const response = await api.patch<ApiResponse<Activity>>(`/api/v1/activities/${id}`, payload)
    return response.data
  },

  /**
   * Soft-deletes an activity record.
   */
  async delete(id: number): Promise<ApiResponse<{ id: number }>> {
    const response = await api.delete<ApiResponse<{ id: number }>>(`/api/v1/activities/${id}`)
    return response.data
  },

  /**
   * Uploads and imports activities from up to 3 Excel (.xlsx or .xls) files.
   */
  async importExcel(files: File | File[], signal?: AbortSignal): Promise<ApiResponse<ActivityImportResult>> {
    const formData = new FormData()
    if (Array.isArray(files)) {
      files.forEach((f) => formData.append('files', f))
      if (files.length > 0) {
        formData.append('file', files[0])
      }
    } else {
      formData.append('files', files)
      formData.append('file', files)
    }

    const response = await api.post<ApiResponse<ActivityImportResult>>(
      '/api/v1/activities/import',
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
