export type KursType = 'kmk' | 'jisdor' | 'ondemand'
export type ShipmentType = 'export' | 'import' | 'domestic'
export type WeightType = 'net' | 'gross' | 'troyounce'
export type InstCombineType = 'split_flat' | 'base_additional' | 'unique_trip_commodity_precedence'

export interface ClientShipment {
  id?: number
  client_id?: number
  shipment: ShipmentType
  weight_type: WeightType
  troyounce_rate?: number | null
  inst_combine?: InstCombineType | null
  created_at?: string
  updated_at?: string
}

export interface Client {
  client_id: number
  nama: string
  bill_to_name?: string
  npwp?: string
  kurs: KursType
  alamat?: string
  carrier_code?: string | null
  shipments?: ClientShipment[]
  modified_by?: string
  created_at: string
  updated_at: string
  deleted_at?: string | null
}

export interface ClientFilter {
  search?: string
  kurs?: string
  page?: number
  limit?: number
}

export interface ClientPagination {
  total: number
  page: number
  limit: number
  items: Client[]
}

export interface ClientReferenceItem {
  client_id: number
  nama: string
  kurs: KursType
}

export interface ClientReferenceFilter {
  client_id?: number
  nama?: string
  search?: string
  page?: number
  limit?: number
}

export interface CreateClientDTO {
  nama?: string
  bill_to_name?: string
  npwp?: string
  kurs: KursType
  alamat?: string
  carrier_code?: string | null
  shipments?: ClientShipment[]
}

export interface UpdateClientDTO {
  nama?: string
  bill_to_name?: string
  npwp?: string
  kurs?: KursType
  alamat?: string
  carrier_code?: string | null
  shipments?: ClientShipment[]
}

