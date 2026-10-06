export type KursType = 'kmk' | 'jisdor' | 'bca' | 'ondemand'
export type WeightType = 'net' | 'gross' | 'tryounce'

export interface Client {
  client_id: number
  nama: string
  npwp?: string
  kurs: KursType
  alamat?: string
  carrier_code?: string | null
  weight_type: WeightType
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

export interface CreateClientDTO {
  nama: string
  npwp?: string
  kurs: KursType
  alamat?: string
  carrier_code?: string | null
  weight_type?: WeightType
}

export interface UpdateClientDTO {
  nama?: string
  npwp?: string
  kurs?: KursType
  alamat?: string
  carrier_code?: string | null
  weight_type?: WeightType
}

