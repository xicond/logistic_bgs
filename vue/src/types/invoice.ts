import type { Client } from './client'
import type { ActivityUoM } from './activity'
import type { ProformaChargeColumn } from './proforma'

export interface InvoiceDetail {
  id: number
  invoice_id: number
  activity_id?: number
  client_id?: number
  quotation_client_id?: number
  client: string
  sub_client?: string
  category?: string
  commodity?: string
  bill_to_1?: string
  bill_to_2?: string
  ref_no?: string
  from?: string
  to?: string
  from_address?: string
  to_address?: string
  from_post_code?: string
  to_post_code?: string
  method?: string
  shipment?: string
  shipment_no?: string
  cash_advance_no?: string
  req_form?: string
  instruction_no: string
  or_number?: string
  uom?: ActivityUoM
  crews_outgoing?: string
  crews_incoming?: string
  weight_netto: number
  weight_gross: number
  chargeable_weight: number
  box: number
  cur_amount?: string
  value_usd: number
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
  matched_route_name?: string
  quotation_id?: number | null
  quotation_route_id?: number | null

  charges: Record<string, any>
  vat_type: string
  currency: string
  kurs_type?: string
  exchange_rate?: number
  subtotal_no_vat: number
  subtotal_vat_1_1: number
  subtotal_vat_11: number
  total: number
  total_idr?: number
  insurance_details?: Array<{
    currency_code: string
    amount: number
    exchange_rate: number
    amount_idr: number
    insurance_rate: number
    insurance_amount_idr: number
  }>

  modified_by?: string
  created_at: string
  modified_at: string
}

export interface InvoiceFooterCharges {
  column_totals: Record<string, any>
  total_no_vat: number
  total_vat_1_1: number
  total_vat_11: number
  subtotal: number
  vat_1_1_amount: number
  vat_11_amount: number
  total_vat: number
  grand_total: number
  currency: string
  charge_columns: ProformaChargeColumn[]
  no_vat_columns: string[]
  vat_1_1_columns: string[]
  vat_11_columns: string[]
  subtotal_no_vat_idr?: number
  subtotal_vat_1_1_idr?: number
  subtotal_vat_11_idr?: number
  grand_total_idr?: number
  exchange_rate?: number
  kurs_type?: string
}

export interface Invoice {
  id: number
  invoice_number: string
  period: string
  client_id?: number | null
  client_detail?: Client
  client_name?: string | null
  bill_to_id?: number | null
  bill_to_detail?: Client
  bill_to?: string
  start_date?: string
  due_date?: string
  shipment?: string
  currency: string
  exchange_rate: number
  kurs_type?: string
  charges: InvoiceFooterCharges | Record<string, any>
  subtotal_no_vat: number
  subtotal_vat_1_1: number
  subtotal_vat_11: number
  total_vat: number
  grand_total: number
  subtotal_no_vat_idr?: number
  subtotal_vat_1_1_idr?: number
  subtotal_vat_11_idr?: number
  grand_total_idr?: number
  total_activities: number
  details?: InvoiceDetail[]
  modified_by?: string
  created_at: string
  modified_at: string
}

export interface GenerateInvoiceRequest {
  invoice_number: string
  period: string
  client_id?: number | null
  client_name?: string | null
  bill_to_id?: number | null
  bill_to?: string
  bill_to_1?: string
  start_date: string
  due_date: string
  shipment?: string
  exchange_rate?: number
  activity_ids: number[]
}

export interface InvoiceFilter {
  page?: number
  limit?: number
  invoice_number?: string
  client_id?: number | null
  client_name?: string
  bill_to_id?: number | null
  bill_to?: string
  period?: string
  start_date?: string
  due_date?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface InvoicePagination {
  total: number
  page: number
  limit: number
  data: Invoice[]
}
