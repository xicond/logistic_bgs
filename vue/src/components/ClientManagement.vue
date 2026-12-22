<template>
  <div class="client-management">
    <!-- Action / Filter Header -->
    <div class="glass-panel filter-panel">
      <div class="filter-left">
        <el-input v-model="filter.search" placeholder="Search by client name or NPWP..." clearable class="search-input"
          tabindex="1" @clear="handleSearch" @keyup.enter="handleSearch">
          <template #prefix>
            <el-icon>
              <Search />
            </el-icon>
          </template>
        </el-input>

        <el-select v-model="filter.kurs" placeholder="Filter by Kurs" clearable class="kurs-select" tabindex="2"
          @change="handleSearch">
          <el-option label="All Kurs Rates" value="" />
          <el-option label="KMK (Kementerian Keuangan)" value="kmk" />
          <el-option label="JISDOR (Bank Indonesia)" value="jisdor" />
          <el-option label="On Demand (Negotiated)" value="ondemand" />
        </el-select>

        <div class="filter-actions">
          <el-button type="primary" plain tabindex="3" @click="handleSearch">
            <el-icon>
              <Filter />
            </el-icon> Filter
          </el-button>

          <el-button plain tabindex="4" @click="resetFilter">
            <el-icon>
              <Refresh />
            </el-icon> Reset
          </el-button>
        </div>
      </div>

      <div class="filter-right">
        <el-button v-if="canCreate('client')" type="primary" class="add-btn" :disabled="!isOnline" tabindex="5"
          @click="openCreateDialog">
          <el-icon>
            <Plus />
          </el-icon>&nbsp;New Client
        </el-button>
      </div>
    </div>

    <!-- Data Table Panel -->
    <div class="glass-panel table-panel">
      <el-table v-loading="loading" :data="clients" style="width: 100%"
        empty-text="No clients found matching the criteria" class="custom-table">
        <el-table-column v-if="!isMobile" type="index" :index="(i: number) => (filter.page - 1) * filter.limit + i + 1"
          label="No." width="65" align="center" />

        <el-table-column prop="bill_to_name" label="Name" min-width="200">
          <template #default="{ row }">
            <div class="name-cell">
              <div class="avatar-icon">
                <el-icon>
                  <OfficeBuilding />
                </el-icon>
              </div>
              <div class="name-info">
                <span class="client-name">{{ row.bill_to_name || row.nama }}</span>
                <span v-if="row.bill_to_name && row.nama && row.bill_to_name !== row.nama" class="meta-sub">
                  Name: {{ row.nama }}
                </span>
                <span class="meta-sub">Modified by: {{ row.modified_by || 'system' }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="kurs" label="Exchange Rate (Kurs)" width="150" align="center">
          <template #default="{ row }">
            <el-tag :type="getKursTagType(row.kurs)" effect="dark" round class="kurs-tag">
              {{ row.kurs.toUpperCase() }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="Shipment Config (Weight / Combine)" min-width="290">
          <template #default="{ row }">
            <div class="shipment-config-list">
              <div v-for="cfg in getOrderedShipments(row.shipments)" :key="cfg.shipment" class="shipment-config-row">
                <el-tag size="small" :type="getShipmentTagType(cfg.shipment)" effect="dark" class="shipment-badge">
                  {{ cfg.shipment.toUpperCase() }}
                </el-tag>
                <el-tag :type="getWeightTagType(cfg.weight_type)" size="small" effect="light">
                  {{ (cfg.weight_type || 'net').toUpperCase() }}
                </el-tag>
                <span v-if="cfg.weight_type === 'troyounce' && cfg.troyounce_rate" class="rate-subtext">
                  @{{ cfg.troyounce_rate }}
                </span>
                <el-tag v-if="cfg.inst_combine === 'split_flat'" size="small" type="success" effect="plain">
                  Split Flat
                </el-tag>
                <el-tag v-else-if="cfg.inst_combine === 'base_additional'" size="small" type="warning" effect="plain">
                  Base + Add
                </el-tag>
                <el-tag v-else-if="cfg.inst_combine === 'unique_trip_commodity_precedence'" size="small" type="primary"
                  effect="plain">
                  Unique Trip
                </el-tag>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="npwp" label="NPWP" width="180">
          <template #default="{ row }">
            <span v-if="row.npwp" class="npwp-tag">{{ row.npwp }}</span>
            <span v-else class="text-muted">-</span>
          </template>
        </el-table-column>

        <el-table-column prop="alamat" label="Address" min-width="220" show-overflow-tooltip>
          <template #default="{ row }">
            <span>{{ row.alamat || '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column prop="created_at" label="Created At" width="160">
          <template #default="{ row }">
            <span class="date-text">{{ formatDate(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="Actions" width="140" align="center" :fixed="isDesktop ? 'right' : false">
          <template #default="{ row }">
            <div class="action-buttons">
              <el-button v-if="canUpdate('client')" type="primary" link size="small" @click="openEditDialog(row)">
                <el-icon>
                  <Edit />
                </el-icon> Edit
              </el-button>
              <el-button v-if="canDelete('client')" type="danger" link size="small" :disabled="!isOnline"
                @click="confirmDelete(row)">
                <el-icon>
                  <Delete />
                </el-icon> Delete
              </el-button>
              <span v-if="!canUpdate('client') && !canDelete('client')" class="text-muted">
                Read-only
              </span>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination -->
      <div class="pagination-footer">
        <span class="total-text">Showing {{ clients.length }} of {{ total }} clients</span>
        <el-pagination v-model:current-page="filter.page" v-model:page-size="filter.limit" :page-sizes="[10, 20, 50]"
          :total="total" :layout="paginationLayout" :small="!isDesktop" :pager-count="isDesktop ? 7 : 5" background
          @size-change="handleSizeChange" @current-change="handlePageChange" />
      </div>
    </div>

    <!-- Create / Edit Dialog -->
    <el-dialog v-model="dialogVisible" :title="isEditing ? 'Edit Client Profile' : 'Register New Client'"
      :width="isMobile ? '95%' : '680px'" destroy-on-close class="client-modal">
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" class="client-form">
        <el-form-item label="Bill To Name" prop="bill_to_name">
          <el-input v-model="form.bill_to_name" placeholder="e.g. PT Mitra Logistik Utama" maxlength="255"
            show-word-limit tabindex="9" />
        </el-form-item>

        <el-form-item label="Company / Client Name (Legacy)" prop="nama">
          <el-input v-model="form.nama" placeholder="Defaults to Bill To Name if left blank" maxlength="255"
            show-word-limit tabindex="10" />
        </el-form-item>

        <el-form-item label="NPWP (Tax Identification)" prop="npwp">
          <el-input v-model="form.npwp" placeholder="e.g. 01.234.567.8-901.000" maxlength="64" tabindex="11" />
        </el-form-item>

        <el-form-item label="Default Kurs (Exchange Rate Basis)" prop="kurs">
          <el-select v-model="form.kurs" placeholder="Select Kurs classification" style="width: 100%" tabindex="12">
            <el-option label="KMK (Kementerian Keuangan)" value="kmk" />
            <el-option label="JISDOR (Bank Indonesia)" value="jisdor" />
            <el-option label="On Demand (Negotiated Rate)" value="ondemand" />
          </el-select>
        </el-form-item>

        <el-divider content-position="left">Shipment Billing Config (Export / Import / Domestic)</el-divider>

        <div class="shipment-cards">
          <div v-for="(cfg, idx) in form.shipments" :key="cfg.shipment" class="shipment-card">
            <div class="shipment-card-header">
              <el-tag size="small" :type="getShipmentTagType(cfg.shipment)" effect="dark">
                {{ cfg.shipment.toUpperCase() }}
              </el-tag>
            </div>
            <div class="shipment-card-grid">
              <el-form-item label="Weight Type Basis" :prop="`shipments.${idx}.weight_type`" class="compact-form-item">
                <el-select v-model="cfg.weight_type" placeholder="Select Weight Basis" style="width: 100%"
                  :tabindex="14 + idx * 3" @change="(val: WeightType) => handleWeightTypeChange(cfg, val)">
                  <el-option label="Net Weight (net)" value="net" />
                  <el-option label="Gross Weight (gross)" value="gross" />
                  <el-option label="Troy Ounce (troyounce)" value="troyounce" />
                </el-select>
              </el-form-item>

              <el-form-item label="Instruction Combine Mode" :prop="`shipments.${idx}.inst_combine`"
                class="compact-form-item">
                <el-select v-model="cfg.inst_combine" placeholder="None (Default)" clearable style="width: 100%"
                  :tabindex="15 + idx * 3">
                  <el-option label="None (Default)" :value="null" />
                  <el-option label="Split Flat (split_flat)" value="split_flat" />
                  <el-option label="Base + Additional (base_additional)" value="base_additional" />
                  <el-option label="Unique Trip + Commodity Precedence"
                    value="unique_trip_commodity_precedence" />
                </el-select>
              </el-form-item>

              <el-form-item v-if="cfg.weight_type === 'troyounce'" label="Troy Ounce Rate (per Kg)"
                :prop="`shipments.${idx}.troyounce_rate`" :rules="troyounceRateRule(cfg)" class="compact-form-item">
                <el-input-number v-model="cfg.troyounce_rate" :precision="3" :step="0.001" :min="32.001" :max="32.700"
                  placeholder="32.XXX" style="width: 100%" :tabindex="16 + idx * 3" />
              </el-form-item>
            </div>
          </div>
        </div>

        <el-form-item label="Address" prop="alamat">
          <el-input v-model="form.alamat" type="textarea" :rows="3"
            placeholder="Complete warehouse or office address..." maxlength="1000" show-word-limit tabindex="24" />
        </el-form-item>
      </el-form>

      <template #footer>
        <span class="dialog-footer">
          <el-button tabindex="25" @click="dialogVisible = false">Cancel</el-button>
          <el-button type="primary" :loading="submitLoading" :disabled="submitLoading || !isOnline" tabindex="26"
            @click="submitForm">
            {{ isEditing ? 'Save Changes' : 'Create Client' }}
          </el-button>
        </span>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onUnmounted, nextTick } from 'vue'
import { useOnline } from '@vueuse/core'
import axios from 'axios'
import { ElMessage, ElMessageBox } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import {
  Search,
  Filter,
  Refresh,
  Plus,
  Edit,
  Delete,
  OfficeBuilding,
  // Upload,
} from '@element-plus/icons-vue'
import { clientService } from '@/services/client.service'
import { usePermissions } from '@/composables/usePermissions'
import { useResponsive } from '@/composables/useResponsive'
import { useQuerySync } from '@/composables/useQuerySync'
import type { Client, ClientShipment, KursType, ShipmentType, WeightType } from '@/types/client'

const SHIPMENT_ORDER: ShipmentType[] = ['export', 'import', 'domestic']

function createDefaultShipments(): ClientShipment[] {
  return SHIPMENT_ORDER.map((shipment) => ({
    shipment,
    weight_type: 'net' as WeightType,
    troyounce_rate: 32.151,
    inst_combine: null,
  }))
}

function getOrderedShipments(raw?: ClientShipment[]): ClientShipment[] {
  const byType = new Map<ShipmentType, ClientShipment>()
  for (const s of raw || []) {
    byType.set(s.shipment, s)
  }
  return SHIPMENT_ORDER.map((shipment) => {
    const existing = byType.get(shipment)
    if (existing) {
      return {
        ...existing,
        weight_type: existing.weight_type || 'net',
        troyounce_rate: existing.troyounce_rate ?? 32.151,
        inst_combine: existing.inst_combine ?? null,
      }
    }
    return {
      shipment,
      weight_type: 'net',
      troyounce_rate: 32.151,
      inst_combine: null,
    }
  })
}

function getShipmentTagType(s: ShipmentType): 'primary' | 'success' | 'warning' | 'info' {
  switch (s) {
    case 'export':
      return 'warning'
    case 'import':
      return 'success'
    case 'domestic':
      return 'primary'
    default:
      return 'info'
  }
}

const { canCreate, canUpdate, canDelete } = usePermissions()
const { isMobile, isDesktop } = useResponsive()
const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()
const isOnline = useOnline()

const loading = ref(false)
const submitLoading = ref(false)
const dialogVisible = ref(false)
const isEditing = ref(false)
const editingId = ref<number | null>(null)
const formRef = ref<FormInstance>()

const clients = ref<Client[]>([])
const total = ref(0)

const filter = reactive({
  search: getQueryString('search', ''),
  kurs: getQueryString('kurs', ''),
  page: getQueryNumber('page', 1) || 1,
  limit: getQueryNumber('limit', 10) || 10,
})

const syncUrl = () => {
  syncQuery(
    {
      search: filter.search,
      kurs: filter.kurs,
      page: filter.page,
      limit: filter.limit,
    },
    {
      page: 1,
      limit: 10,
    }
  )
}

const form = reactive<{
  nama: string
  bill_to_name: string
  npwp: string
  kurs: KursType
  carrier_code: string
  shipments: ClientShipment[]
  alamat: string
}>({
  nama: '',
  bill_to_name: '',
  npwp: '',
  kurs: 'kmk',
  carrier_code: '',
  shipments: createDefaultShipments(),
  alamat: '',
})

const rules: FormRules = {
  bill_to_name: [
    { required: true, message: 'Bill To Name is required', trigger: 'blur' },
    { min: 2, max: 255, message: 'Bill To Name must be between 2 and 255 characters', trigger: 'blur' },
  ],
  nama: [
    { max: 255, message: 'Name must be at most 255 characters', trigger: 'blur' },
  ],
  kurs: [
    { required: true, message: 'Kurs selection is required', trigger: 'change' },
  ],
}

function troyounceRateRule(cfg: ClientShipment) {
  return [
    {
      validator: (_rule: unknown, value: number | null | undefined, callback: (err?: Error) => void) => {
        if (cfg.weight_type === 'troyounce') {
          if (value === null || value === undefined || value <= 32 || value >= 32.7) {
            callback(new Error('Troy ounce rate must be greater than 32 and less than 32.7'))
            return
          }
        }
        callback()
      },
      trigger: ['blur', 'change'],
    },
  ]
}

function getKursTagType(kurs: KursType): 'primary' | 'success' | 'warning' | 'info' {
  switch (kurs) {
    case 'kmk':
      return 'primary'
    case 'jisdor':
      return 'success'
    case 'ondemand':
      return 'info'
    default:
      return 'info'
  }
}

function getWeightTagType(w: WeightType): 'primary' | 'success' | 'warning' | 'info' {
  switch (w) {
    case 'net':
      return 'primary'
    case 'gross':
      return 'success'
    case 'troyounce':
      return 'warning'
    default:
      return 'info'
  }
}

function handleWeightTypeChange(cfg: ClientShipment, val: WeightType) {
  if (val === 'troyounce' && (!cfg.troyounce_rate || cfg.troyounce_rate <= 32 || cfg.troyounce_rate >= 32.7)) {
    cfg.troyounce_rate = 32.151
  }
}

function formatDate(isoString: string): string {
  if (!isoString) return '-'
  try {
    const d = new Date(isoString)
    return d.toLocaleDateString('id-ID', {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  } catch {
    return isoString
  }
}

let currentAbortController: AbortController | null = null

async function loadClients() {
  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController
  loading.value = true
  try {
    const res = await clientService.list({
      search: filter.search || undefined,
      kurs: filter.kurs || undefined,
      page: filter.page,
      limit: filter.limit,
    }, controller.signal)

    if (res.data) {
      clients.value = (Array.isArray(res.data) ? res.data : (res.data as any).items || (res.data as any).data) || []
      total.value = res.pagination?.total ?? (res.data as any)?.total ?? 0
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    ElMessage.error('Failed to load clients')
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

function handleSearch() {
  filter.page = 1
  syncUrl()
  loadClients()
}

function resetFilter() {
  filter.search = ''
  filter.kurs = ''
  filter.page = 1
  syncUrl()
  loadClients()
}

const paginationLayout = computed(() => {
  const isSingle = total.value <= (filter.limit || 10)
  if (isSingle) {
    return isMobile.value ? '' : 'sizes'
  }
  return isMobile.value ? 'prev, pager, next' : (isDesktop.value ? 'sizes, prev, pager, next, jumper' : 'sizes, prev, pager, next')
})

function handlePageChange(newPage: number) {
  filter.page = newPage
  syncUrl()
  loadClients()
}

function handleSizeChange(newLimit: number) {
  filter.limit = newLimit
  filter.page = 1
  syncUrl()
  loadClients()
}

watch(
  () => [route.query.search, route.query.kurs, route.query.page, route.query.limit],
  () => {
    const s = getQueryString('search', '')
    const k = getQueryString('kurs', '')
    const p = getQueryNumber('page', 1) || 1
    const l = getQueryNumber('limit', 10) || 10

    if (
      filter.search !== s ||
      filter.kurs !== k ||
      filter.page !== p ||
      filter.limit !== l
    ) {
      filter.search = s
      filter.kurs = k
      filter.page = p
      filter.limit = l
      loadClients()
    }
  }
)

// const seedLoading = ref(false)
// async function handleSeedFromExcel() {
//   try {
//     await ElMessageBox.confirm(
//       'Extract and seed all possible clients from the Excel dataset with fake NPWP 1234567890123456, KMK kurs, and generated addresses?',
//       'Seed Clients from Excel',
//       {
//         confirmButtonText: 'Proceed Seed',
//         cancelButtonText: 'Cancel',
//         type: 'info',
//       }
//     )
//     seedLoading.value = true
//     const res = await clientService.seedFromExcel()
//     ElMessage.success(res.message || `Successfully processed: ${res.data?.seeded_count || 0} clients seeded`)
//     await loadClients()
//   } catch (err: unknown) {
//     if (err !== 'cancel') {
//       const errorMsg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message || 'Failed to seed clients'
//       ElMessage.error(errorMsg)
//     }
//   } finally {
//     seedLoading.value = false
//   }
// }

function openCreateDialog() {
  isEditing.value = false
  editingId.value = null
  form.nama = ''
  form.bill_to_name = ''
  form.npwp = ''
  form.kurs = 'kmk'
  form.carrier_code = ''
  form.shipments = createDefaultShipments()
  form.alamat = ''
  dialogVisible.value = true
}

function openEditDialog(row: Client) {
  isEditing.value = true
  editingId.value = row.client_id
  form.nama = row.nama
  form.bill_to_name = row.bill_to_name || row.nama || ''
  form.npwp = row.npwp || ''
  form.kurs = row.kurs
  form.carrier_code = row.carrier_code || ''
  form.shipments = getOrderedShipments(row.shipments)
  form.alamat = row.alamat || ''
  dialogVisible.value = true
}

async function submitForm() {
  if (!formRef.value) return
  await formRef.value.validate(async (valid, invalidFields) => {
    if (!valid) {
      if (invalidFields) {
        const firstField = Object.keys(invalidFields)[0]
        nextTick(() => {
          const el = document.querySelector(`[prop="${firstField}"] input, [prop="${firstField}"] select, [name="${firstField}"]`) as HTMLElement | null
          if (el) {
            el.focus()
            el.scrollIntoView({ behavior: 'smooth', block: 'center' })
          }
        })
      }
      return
    }

    submitLoading.value = true
    try {
      const shipmentsPayload: ClientShipment[] = form.shipments.map((s) => ({
        shipment: s.shipment,
        weight_type: s.weight_type,
        troyounce_rate: s.weight_type === 'troyounce' ? (s.troyounce_rate || 32.151) : null,
        inst_combine: s.inst_combine || null,
      }))
      const effectiveNama = form.nama.trim() || form.bill_to_name.trim()
      if (isEditing.value && editingId.value) {
        await clientService.update(editingId.value, {
          nama: effectiveNama,
          bill_to_name: form.bill_to_name.trim(),
          npwp: form.npwp,
          kurs: form.kurs,
          carrier_code: form.carrier_code || null,
          shipments: shipmentsPayload,
          alamat: form.alamat,
        })
        ElMessage.success('Client profile updated successfully')
      } else {
        await clientService.create({
          nama: effectiveNama,
          bill_to_name: form.bill_to_name.trim(),
          npwp: form.npwp,
          kurs: form.kurs,
          carrier_code: form.carrier_code || null,
          shipments: shipmentsPayload,
          alamat: form.alamat,
        })
        ElMessage.success('Client registered successfully')
      }
      dialogVisible.value = false
      loadClients()
    } catch (err: unknown) {
      const errorMsg = (err as { response?: { data?: { errors?: Record<string, string[]> | string; message?: string } } })?.response?.data
      if (errorMsg?.errors && typeof errorMsg.errors === 'object') {
        const firstField = Object.keys(errorMsg.errors)[0]
        const detail = errorMsg.errors[firstField]?.[0] || 'Validation failed'
        ElMessage.error(`${firstField}: ${detail}`)
        nextTick(() => {
          const el = document.querySelector(`[prop="${firstField}"] input, [prop="${firstField}"] select, [name="${firstField}"]`) as HTMLElement | null
          if (el) {
            el.focus()
            el.scrollIntoView({ behavior: 'smooth', block: 'center' })
          }
        })
      } else {
        ElMessage.error(errorMsg?.message || 'Operation failed')
      }
    } finally {
      submitLoading.value = false
    }
  })
}

function confirmDelete(row: Client) {
  ElMessageBox.confirm(
    `Are you sure you want to delete client "${row.nama}"? This action can be reversed via audit records.`,
    'Confirm Client Deletion',
    {
      confirmButtonText: 'Delete Client',
      cancelButtonText: 'Cancel',
      type: 'warning',
      confirmButtonClass: 'el-button--danger',
    }
  )
    .then(async () => {
      try {
        await clientService.delete(row.client_id)
        ElMessage.success('Client deleted successfully')
        loadClients()
      } catch (err) {
        ElMessage.error('Failed to delete client')
      }
    })
    .catch(() => {
      // User cancelled
    })
}

// Immediate data fetch during Vue setup for fastest TTI
loadClients()

onUnmounted(() => {
  if (currentAbortController) currentAbortController.abort()
})
</script>

<style scoped>
.client-management {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.filter-panel {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 16px;
  padding: 18px 24px;
  border-radius: 16px;
}

.filter-left {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.filter-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.search-input {
  width: 280px;
}

.kurs-select {
  width: 220px;
}

.add-btn {
  background: linear-gradient(135deg, #3b82f6, #6366f1);
  border: none;
  font-weight: 600;
  box-shadow: 0 4px 12px rgba(59, 130, 246, 0.3);
}

.table-panel {
  padding: 24px;
  border-radius: 16px;
}

.id-badge {
  font-family: monospace;
  font-weight: 700;
  color: var(--el-color-primary);
  background: rgba(59, 130, 246, 0.1);
  padding: 2px 8px;
  border-radius: 6px;
}

.name-cell {
  display: flex;
  align-items: center;
  gap: 12px;
}

.avatar-icon {
  width: 36px;
  height: 36px;
  border-radius: 8px;
  background: rgba(99, 102, 241, 0.15);
  color: #6366f1;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
}

.name-info {
  display: flex;
  flex-direction: column;
}

.client-name {
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.meta-sub {
  font-size: 11px;
  color: var(--el-text-color-secondary);
}

.npwp-tag {
  font-family: monospace;
  font-size: 12px;
  padding: 2px 6px;
  background: var(--bg-tag);
  color: var(--text-primary);
  border: 1px solid var(--border-color);
  border-radius: 4px;
}

.kurs-tag {
  font-weight: 700;
  letter-spacing: 0.5px;
}

.date-text {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.shipment-config-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.shipment-config-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.shipment-badge {
  min-width: 72px;
  text-align: center;
  font-weight: 700;
  letter-spacing: 0.3px;
}

.rate-subtext {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  font-family: monospace;
}

.shipment-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 16px;
}

.shipment-card {
  border: 1px solid var(--border-color);
  border-radius: 10px;
  padding: 12px;
  background: var(--el-fill-color-lighter);
}

.shipment-card-header {
  margin-bottom: 10px;
}

.shipment-card-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 10px;
}

.compact-form-item {
  margin-bottom: 0;
}

.action-buttons {
  display: flex;
  gap: 8px;
  justify-content: center;
}

.pagination-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--border-color);
  flex-wrap: wrap;
  gap: 12px;
}

.total-text {
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

/* Responsive Media Queries utilizing Tailwind Breakpoint sizes */
/* Tailwind md: 768px (Mobile < 768px) */
@media (max-width: 767px) {
  .filter-panel {
    flex-direction: column;
    align-items: stretch;
    padding: 14px;
    gap: 12px;
  }

  .filter-left {
    flex-direction: column;
    align-items: stretch;
    width: 100%;
    gap: 10px;
  }

  .filter-actions {
    width: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .filter-actions .el-button {
    flex: 1 1 auto;
  }

  .filter-right {
    width: 100%;
  }

  .search-input,
  .kurs-select {
    width: 100% !important;
  }

  .add-btn {
    width: 100%;
  }

  .table-panel {
    padding: 12px;
    border-radius: 12px;
    overflow-x: auto;
  }

  .pagination-footer {
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }
}

.rate-subtext {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  margin-top: 2px;
}
</style>
