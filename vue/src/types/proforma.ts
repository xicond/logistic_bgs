import type { Client } from './client'

export interface ProformaFilter {
  client_id?: number | null
  client_name?: string
  start_date: string
  due_date: string
  exchange_rate?: number
}

export type ProformaChargeValue = number | { Collect: number; Delivery: number }

export interface ProformaChargeColumn {
  charge_name: string
  is_include_vat: boolean
  sort_order: number
  charge_denom?: string
  charge_matrix?: string
  sub_columns?: string[]
}

export interface ProformaActivityRow {
  activity_id: number
  instruction_no: string
  or_number: string
  awb_smu: string
  client: string
  client_id?: number | null
  from: string
  to: string
  shipment: string
  method: string
  start: string | null
  due: string | null
  weight_netto: number
  weight_gross: number
  chargeable_weight: number
  value_usd: number
  cur_amount?: string
  matched_route_name: string
  charges_usd: Record<string, ProformaChargeValue>
  charges_idr: Record<string, ProformaChargeValue>
  subtotal_exclude_vat_usd: number
  subtotal_include_vat_usd: number
  total_usd: number
  subtotal_exclude_vat_idr: number
  subtotal_include_vat_idr: number
  total_idr: number
  insurance_details?: ProformaInsuranceDetail[]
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
  column_totals_usd: Record<string, ProformaChargeValue>
  column_totals_idr: Record<string, ProformaChargeValue>
  total_exclude_vat_usd: number
  total_include_vat_usd: number
  grand_total_usd: number
  total_exclude_vat_idr: number
  total_include_vat_idr: number
  grand_total_idr: number
}

export interface ProformaResult {
  client?: Client
  client_name: string
  start_date: string
  due_date: string
  exchange_rate: number
  kurs_type: string
  charge_columns: ProformaChargeColumn[]
  exclude_vat_columns: string[]
  include_vat_columns: string[]
  rows: ProformaActivityRow[]
  summary: ProformaSummary
  warnings?: string[]
  temp_table_name?: string
}
