import type { Client } from './client'

export interface BillToClientOption {
  client_id: number
  nama: string
}

export interface ProformaFilter {
  client_id?: number | null
  client_name?: string
  bill_to_1?: string
  start_date: string
  due_date: string
  shipment?: 'domestic' | 'import' | 'export' | string
  commodity?: string[]
  exchange_rate?: number
  view_mode?: 'both' | 'usd' | 'idr' | string
  invoice_status?: 'all' | 'uninvoiced' | 'invoiced' | string
}

export type ProformaChargeValue = number | { Collect: number; Delivery: number }

export interface ProformaChargeColumn {
  charge_name: string
  is_include_vat?: '1_1' | '11' | null
  sort_order: number
  charge_denom?: string
  charge_matrix?: string
  sub_columns?: string[]
}

export interface AWBNotes {
  total: string
  items: Array<Record<string, string>>
}

export interface ProformaActivityRow {
  activity_id: number
  instruction_no: string
  or_number: string
  category?: string
  commodity?: string
  awb_smu: string
  client: string
  client_id?: number | null
  quotation_client_id?: number | null
  from: string
  to: string
  from_address?: string
  to_address?: string
  from_post_code?: string | null
  to_post_code?: string | null
  shipment: string
  method: string
  start: string | null
  due: string | null
  weight_netto: number
  weight_gross: number
  chargeable_weight: number
  uom?: 'Kg' | 'Gram' | null
  value_usd: number
  cur_amount?: string
  quotation_id?: number | null
  quotation_route_id?: number | null
  matched_route_name: string
  is_expired_route?: boolean
  expired_warning?: string
  uom_warning?: string
  original_uom?: 'Kg' | 'Gram' | null
  awb_notes?: AWBNotes | null
  currency: string
  charges: Record<string, any>
  subtotal_no_vat?: number
  subtotal_vat_1_1?: number
  subtotal_vat_11?: number
  subtotal_exclude_vat?: number
  subtotal_include_vat?: number
  total: number
  subtotal_no_vat_idr?: number
  subtotal_vat_1_1_idr?: number
  subtotal_vat_11_idr?: number
  subtotal_exclude_vat_idr?: number
  subtotal_include_vat_idr?: number
  total_idr?: number
  insurance_details?: ProformaInsuranceDetail[]
  _orNumbers?: string[]
  is_invoiced?: boolean
  invoice_id?: number | null
  invoice_number?: string
  invoice_detail_id?: number | null
}

export interface ProformaInsuranceDetail {
  currency_code: string
  amount: number
  exchange_rate: number
  amount_idr: number
  insurance_rate: number
  insurance_amount_idr: number
}

export interface ProformaSummary {
  currency: string
  column_totals: Record<string, any>
  total_no_vat?: number
  total_vat_1_1?: number
  total_vat_11?: number
  total_exclude_vat?: number
  total_include_vat?: number
  grand_total: number
  total_no_vat_idr?: number
  total_vat_1_1_idr?: number
  total_vat_11_idr?: number
  total_exclude_vat_idr?: number
  total_include_vat_idr?: number
  grand_total_idr?: number
}

export interface ProformaResult {
  client?: Client
  client_name: string
  shipment?: string
  start_date: string
  due_date: string
  exchange_rate: number
  currency_rate?: number
  kurs_type: string
  currency: string
  view_mode?: string
  charge_columns: ProformaChargeColumn[]
  no_vat_columns?: string[]
  vat_1_1_columns?: string[]
  vat_11_columns?: string[]
  exclude_vat_columns?: string[]
  include_vat_columns?: string[]
  rows: ProformaActivityRow[]
  summary: ProformaSummary
  warnings?: string[]
  temp_table_name?: string
  has_invoiced?: boolean
  invoiced_count?: number
  uninvoiced_count?: number
}
