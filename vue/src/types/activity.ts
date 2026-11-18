import type { Client } from '@/types/client'

export type ActivityUoM = 'Kg' | 'Gram'

export interface Activity {
  id: number
  client_id?: number | null
  client_detail?: Client
  quotation_client_id?: number | null
  quotation_client_detail?: Client
  client: string
  sub_client?: string
  category?: string
  bill_to_1?: string
  bill_to_2?: string
  ref_no?: string
  from?: string
  to?: string
  from_address?: string
  to_address?: string
  from_post_code?: string | null
  to_post_code?: string | null
  method?: string
  shipment?: string
  shipment_no?: string
  cash_advance_no?: string
  req_form?: string
  instruction_no: string
  or_number?: string
  uom?: ActivityUoM | null
  crews_outgoing?: string
  crews_incoming?: string
  weight_netto?: number
  weight_gross?: number
  box?: number
  cur_amount?: string
  value_usd?: number
  metal_type?: string
  troy_ounce?: string
  metal_cur?: string
  metal_price?: string
  metal_value_idr?: string
  awb_smu?: string
  start?: string | null
  due?: string | null
  expenses_ticket?: string
  expenses_freight?: string
  expenses_others?: string
  expenses_non_recovery?: string
  expenses_total?: string
  branch_outgoing?: string
  branch_incoming?: string
  vehicle_list?: string
  modified_by?: string | null
  modified_at?: string
  created_at?: string
}

export interface ActivityFilter {
  client?: string
  instruction_no?: string
  or_number?: string
  start?: string
  due?: string
  from?: string
  to?: string
  page?: number
  limit?: number
  sort_by?: string
  sort_order?: string
}

export interface ActivityPagination {
  total: number
  page: number
  limit: number
  data: Activity[]
}

export interface CreateActivityDTO {
  client_id?: number | null
  quotation_client_id?: number | null
  client: string
  sub_client?: string
  category?: string
  bill_to_1?: string
  bill_to_2?: string
  ref_no?: string
  from?: string
  to?: string
  from_address?: string
  to_address?: string
  from_post_code?: string | null
  to_post_code?: string | null
  method?: string
  shipment?: string
  shipment_no?: string
  cash_advance_no?: string
  req_form?: string
  instruction_no: string
  or_number?: string
  uom?: ActivityUoM | null
  crews_outgoing?: string
  crews_incoming?: string
  weight_netto?: number
  weight_gross?: number
  box?: number
  cur_amount?: string
  value_usd?: number
  metal_type?: string
  troy_ounce?: string
  metal_cur?: string
  metal_price?: string
  metal_value_idr?: string
  awb_smu?: string
  start?: string
  due?: string
  expenses_ticket?: string
  expenses_freight?: string
  expenses_others?: string
  expenses_non_recovery?: string
  expenses_total?: string
  branch_outgoing?: string
  branch_incoming?: string
  vehicle_list?: string
}

export interface UpdateActivityDTO extends Partial<CreateActivityDTO> { }
export type ActivityRequest = CreateActivityDTO

export interface ImportWarning {
  row: number
  instruction_no: string
  warning: string
}

export interface ActivityImportResult {
  total_rows: number
  imported_count: number
  error_count: number
  warnings: ImportWarning[]
}
