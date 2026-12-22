import type { Client, ShipmentType } from './client'

export type RouteType = 'domestic' | 'export' | 'import' | 'vaulting'
export type ChargeDenom = 'USD' | 'IDR' | 'Percent'

export type ChargeMatrix =
  | 'per_shipment'
  | 'per_kg'
  | 'per_additional_kg'
  | 'progressive_val_per_base'
  | 'per_base'
  | 'per_vaulting'
  | 'per_value'
  | 'per_day'
  | 'per_holiday'
  | 'per_holiday_base'
  | 'per_night'
  | 'per_night_d2'
  | 'per_trip'
  | 'per_month'
  | 'per_othour'
  | 'per_day_per_delivery'
  | 'per_excess_weight'

export interface QuotationPricingItem {
  _uid?: string
  item_id?: number
  route_id?: number
  charge_name: string
  min_value_tier?: number | string | null
  max_value_tier?: number | string | null
  rate_amount?: number | null
  charge_denom: ChargeDenom
  charge_matrix: ChargeMatrix
  is_include_vat?: '1_1' | '11' | null
  sort_order?: number
}

export interface QuotationRoute {
  _uid?: string
  route_id?: number
  quotation_id?: number
  route_name: string
  carrier_code?: string
  route_type?: RouteType
  origin?: string
  destination?: string
  origin_name?: string
  destination_name?: string
  origin_post_code?: string
  dest_post_code?: string
  viseverse?: boolean
  sort_order?: number
  collapsed?: boolean
  pricing_items?: QuotationPricingItem[]
}

export interface Quotation {
  quotation_id: number
  id?: number
  client_id?: number | null
  client_name: string
  quotation_no: string
  shipping_method: string // Air Domestic | Air International
  shipment?: ShipmentType
  commodity: string[] // ['Silver', 'Gold', ...]
  quotation_validity?: string
  validity_date?: string | null
  accepted_date?: string | null
  remark?: string
  status: 'Draft' | 'Issued' | 'Accepted' | 'Rejected' | 'Expired' | 'Archived' | 'Archieved' | string
  created_by?: string
  modified_by?: string
  created_at: string
  updated_at: string
  deleted_at?: string | null
  client?: Client
  routes?: QuotationRoute[]
}

export interface QuotationFilter {
  search?: string
  client_id?: number
  shipping_method?: string
  shipment?: ShipmentType | string
  commodity?: string
  status?: string | string[]
  origin_name?: string
  destination_name?: string
  carrier_code?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: string
}

export interface QuotationPagination {
  total: number
  page: number
  limit: number
  items: Quotation[]
}

export interface QuotationRequest {
  client_id?: number | null
  client_name?: string
  quotation_no?: string
  shipping_method?: string
  shipment?: ShipmentType | string
  commodity?: string[]
  quotation_validity?: string
  validity_date?: string | null
  accepted_date?: string | null
  remark?: string
  status?: string
  routes?: QuotationRoute[]
}

export type CreateQuotationDTO = QuotationRequest
export type UpdateQuotationDTO = QuotationRequest

export interface ImportJobResponse {
  job_id: string
  sse_url: string
}

export interface ImportJobStatus {
  job_id: string
  status: 'QUEUED' | 'PROCESSING' | 'COMPLETED' | 'FAILED'
  progress: number
  step: string
  error?: string
  quotation_id?: number
  filename?: string
  created_at?: string
}

export interface QuotationImportWarning {
  row: number
  quotation_no?: string
  route_name?: string
  warning: string
}

export interface QuotationImportResult {
  total_rows: number
  imported_count: number
  error_count: number
  warnings: QuotationImportWarning[]
  quotation_ids?: number[]
}

