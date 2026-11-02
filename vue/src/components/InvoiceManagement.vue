<template>
  <div class="invoice-management">
    <!-- Filter Panel -->
    <div class="glass-panel filter-panel">
      <div class="filter-header">
        <div class="panel-title">
          <el-icon class="title-icon">
            <Tickets />
          </el-icon>
          <div>
            <h3>Invoice Management</h3>
            <p class="subtitle">Review, search, and inspect finalized, frozen invoices and pricing matrix details</p>
          </div>
        </div>
      </div>

      <div class="filter-grid">
        <div class="filter-item">
          <label class="filter-label">Invoice Number</label>
          <el-input
            v-model="filter.invoice_number"
            placeholder="Search invoice number..."
            clearable
            tabindex="1"
            @keyup.enter="loadInvoices"
            @clear="loadInvoices"
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">Client Name</label>
          <el-input
            v-model="filter.client_name"
            placeholder="Search client name..."
            clearable
            tabindex="2"
            @keyup.enter="loadInvoices"
            @clear="loadInvoices"
          >
            <template #prefix>
              <el-icon><OfficeBuilding /></el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">Period (e.g. Juni 2026)</label>
          <el-input
            v-model="filter.period"
            placeholder="Search period..."
            clearable
            tabindex="3"
            @keyup.enter="loadInvoices"
            @clear="loadInvoices"
          >
            <template #prefix>
              <el-icon><Calendar /></el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-actions">
          <el-button type="primary" :loading="loading" tabindex="4" @click="loadInvoices">
            <el-icon><Search /></el-icon>
            &nbsp;Search
          </el-button>
          <el-button plain tabindex="5" @click="resetFilter">
            <el-icon><Refresh /></el-icon>
            Reset
          </el-button>
        </div>
      </div>
    </div>

    <!-- Invoices List Table Panel -->
    <div class="glass-panel table-panel">
      <div class="table-header-toolbar">
        <div class="table-title">
          <span class="font-bold">Invoices List</span>
          <el-tag size="small" type="primary" effect="plain" round style="margin-left: 8px;">
            {{ totalInvoices }} Records
          </el-tag>
        </div>
      </div>

      <el-table
        v-loading="loading"
        :data="invoices"
        style="width: 100%"
        class="custom-table"
        stripe
        border
      >
        <el-table-column
          type="index"
          :index="(i: number) => ((filter.page || 1) - 1) * (filter.limit || 20) + i + 1"
          label="No."
          width="60"
          align="center"
        />

        <el-table-column prop="invoice_number" label="Invoice No." min-width="160">
          <template #default="{ row }">
            <span class="font-mono font-bold text-primary">{{ row.invoice_number }}</span>
          </template>
        </el-table-column>

        <el-table-column prop="period" label="Period" min-width="130">
          <template #default="{ row }">
            <el-tag size="small" effect="dark" type="info">{{ row.period }}</el-tag>
          </template>
        </el-table-column>

        <el-table-column prop="client_name" label="Client" min-width="180">
          <template #default="{ row }">
            <span class="font-bold">{{ row.client_name }}</span>
          </template>
        </el-table-column>

        <el-table-column label="Period Dates" min-width="190">
          <template #default="{ row }">
            <span class="font-mono text-secondary text-xs">
              {{ formatDate(row.start_date) }} &rarr; {{ formatDate(row.due_date) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column prop="total_activities" label="Activities" width="110" align="center">
          <template #default="{ row }">
            <el-tag size="small" effect="plain" type="success" round>
              {{ row.total_activities }} acts
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column prop="currency" label="Currency" width="90" align="center">
          <template #default="{ row }">
            <el-tag
              size="small"
              :type="row.currency === 'USD' ? 'success' : 'warning'"
              effect="dark"
            >
              {{ row.currency }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="Grand Total" min-width="180" align="right">
          <template #default="{ row }">
            <div class="font-mono font-bold text-primary">
              {{ row.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.grand_total, row.currency === 'USD' ? 2 : 0) }}
            </div>
            <div v-if="row.currency === 'USD' && row.grand_total_idr" class="font-mono text-xs text-secondary">
              (Rp {{ formatNumber(row.grand_total_idr, 0) }})
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="modified_by" label="Created By" min-width="110">
          <template #default="{ row }">
            <span class="text-xs text-secondary">{{ row.modified_by || '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="Actions" width="150" align="center" fixed="right">
          <template #default="{ row }">
            <el-button-group>
              <el-button
                type="primary"
                size="small"
                plain
                title="View frozen invoice details"
                @click="viewInvoiceDetails(row.id)"
              >
                <el-icon><View /></el-icon>
                &nbsp;Detail
              </el-button>
              <el-button
                v-if="canDeleteInvoice"
                type="danger"
                size="small"
                plain
                title="Delete invoice"
                @click="confirmDelete(row)"
              >
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination -->
      <div class="pagination-wrapper">
        <el-pagination
          v-model:current-page="filter.page"
          v-model:page-size="filter.limit"
          :page-sizes="[10, 20, 50]"
          :total="totalInvoices"
          :layout="paginationLayout"
          @size-change="loadInvoices"
          @current-change="loadInvoices"
        />
      </div>
    </div>

    <!-- Invoice Detail Drawer / Modal -->
    <el-drawer
      v-model="detailDrawerVisible"
      size="85%"
      :title="`Invoice Details: ${activeInvoice?.invoice_number || ''}`"
      destroy-on-close
      class="invoice-detail-drawer"
    >
      <div v-if="detailLoading" v-loading="true" style="min-height: 200px;" />
      <div v-else-if="activeInvoice" class="detail-container">
        <!-- Header Info Cards -->
        <div class="grid-cards meta-summary-cards">
          <div class="dashboard-card glass-panel meta-card">
            <span class="label">Invoice No.</span>
            <span class="val font-mono font-bold text-primary">{{ activeInvoice.invoice_number }}</span>
          </div>
          <div class="dashboard-card glass-panel meta-card">
            <span class="label">Period</span>
            <span class="val font-bold">{{ activeInvoice.period }}</span>
          </div>
          <div class="dashboard-card glass-panel meta-card">
            <span class="label">Client</span>
            <span class="val font-bold">{{ activeInvoice.client_name }}</span>
          </div>
          <div class="dashboard-card glass-panel meta-card">
            <span class="label">Currency & Kurs</span>
            <span class="val font-mono">
              {{ activeInvoice.currency }}
              <span v-if="activeInvoice.exchange_rate > 1">
                (Rp {{ formatNumber(activeInvoice.exchange_rate, 0) }})
              </span>
            </span>
          </div>
          <div class="dashboard-card glass-panel meta-card">
            <span class="label">Grand Total</span>
            <span class="val font-mono font-bold text-success" style="font-size: 16px;">
              {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.grand_total, activeInvoice.currency === 'USD' ? 2 : 0) }}
            </span>
          </div>
        </div>

        <!-- Frozen Charges Footer Breakdown Banner -->
        <div class="glass-panel frozen-footer-panel" style="margin: 16px 0; padding: 14px 18px;">
          <h4 style="margin: 0 0 10px 0; font-size: 14px; color: var(--el-text-color-primary);">
            Frozen Footer Charges Breakdown
          </h4>
          <div class="breakdown-grid">
            <div class="breakdown-item">
              <span class="b-label">Subtotal (No VAT):</span>
              <span class="b-val font-mono">
                {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.subtotal_no_vat, activeInvoice.currency === 'USD' ? 2 : 0) }}
              </span>
            </div>
            <div class="breakdown-item">
              <span class="b-label">Subtotal (VAT 1.1%):</span>
              <span class="b-val font-mono">
                {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.subtotal_vat_1_1, activeInvoice.currency === 'USD' ? 2 : 0) }}
              </span>
            </div>
            <div class="breakdown-item">
              <span class="b-label">Subtotal (VAT 11%):</span>
              <span class="b-val font-mono">
                {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.subtotal_vat_11, activeInvoice.currency === 'USD' ? 2 : 0) }}
              </span>
            </div>
            <div class="breakdown-item">
              <span class="b-label">Total VAT:</span>
              <span class="b-val font-mono font-bold text-warning">
                {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.total_vat, activeInvoice.currency === 'USD' ? 2 : 0) }}
              </span>
            </div>
            <div class="breakdown-item">
              <span class="b-label">Grand Total:</span>
              <span class="b-val font-mono font-bold text-primary">
                {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.grand_total, activeInvoice.currency === 'USD' ? 2 : 0) }}
              </span>
            </div>
          </div>
        </div>

        <!-- Itemized Activities Table -->
        <div class="glass-panel table-panel" style="margin-top: 14px;">
          <div class="table-header-toolbar">
            <div class="table-title">
              <span class="font-bold">Itemized Frozen Cargo Activities ({{ activeInvoice.details?.length || 0 }})</span>
            </div>
          </div>

          <el-table
            :data="activeInvoice.details || []"
            style="width: 100%"
            border
            stripe
            class="custom-table"
          >
            <el-table-column type="index" label="No." width="55" align="center" />
            <el-table-column prop="instruction_no" label="Instruction No." min-width="150">
              <template #default="{ row }">
                <span class="font-mono font-bold">{{ row.instruction_no }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="or_number" label="OR Number" min-width="130">
              <template #default="{ row }">
                <span class="font-mono text-secondary text-xs">{{ row.or_number || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column label="Route" min-width="160">
              <template #default="{ row }">
                <span class="text-xs">{{ row.from }} &rarr; {{ row.to }}</span>
              </template>
            </el-table-column>
            <el-table-column label="Dates" min-width="160">
              <template #default="{ row }">
                <span class="font-mono text-secondary text-xs">
                  {{ formatDate(row.start) }} &rarr; {{ formatDate(row.due) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column prop="chargeable_weight" label="Weight (Kg)" width="110" align="right">
              <template #default="{ row }">
                <span class="font-mono">{{ formatNumber(row.chargeable_weight, 2) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="VAT Type" width="100" align="center">
              <template #default="{ row }">
                <el-tag
                  size="small"
                  :type="row.vat_type === 'vat_11' ? 'primary' : row.vat_type === 'vat_1_1' ? 'warning' : 'info'"
                >
                  {{ row.vat_type }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="Frozen Charges" min-width="220">
              <template #default="{ row }">
                <div class="charges-pills">
                  <template v-for="(val, cName) in row.charges" :key="cName">
                    <el-tag
                      v-if="cName !== 'currency' && cName !== 'value' && val"
                      size="small"
                      effect="plain"
                      style="margin: 2px;"
                    >
                      {{ cName }}: {{ formatChargeVal(val, row.currency) }}
                    </el-tag>
                  </template>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="Row Total" width="140" align="right">
              <template #default="{ row }">
                <span class="font-mono font-bold text-primary">
                  {{ row.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.total, row.currency === 'USD' ? 2 : 0) }}
                </span>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Tickets,
  Search,
  Refresh,
  OfficeBuilding,
  Calendar,
  View,
  Delete,
} from '@element-plus/icons-vue'
import { invoiceService } from '@/services/invoice.service'
import { usePermissions } from '@/composables/usePermissions'
import type { Invoice, InvoiceFilter } from '@/types/invoice'

const { canDeleteInvoice } = usePermissions()

const loading = ref(false)
const invoices = ref<Invoice[]>([])
const totalInvoices = ref(0)

const filter = reactive<InvoiceFilter>({
  page: 1,
  limit: 20,
  invoice_number: '',
  client_name: '',
  period: '',
  sort_by: 'id',
  sort_order: 'desc',
})

const paginationLayout = computed(() => {
  const isSingle = totalInvoices.value <= (filter.limit || 10)
  if (isSingle) {
    return 'total, sizes'
  }
  return 'total, sizes, prev, pager, next, jumper'
})

const detailDrawerVisible = ref(false)
const detailLoading = ref(false)
const activeInvoice = ref<Invoice | null>(null)

async function loadInvoices() {
  loading.value = true
  try {
    const res = await invoiceService.getInvoices(filter)
    if (res.status && res.data) {
      invoices.value = res.data.data
      totalInvoices.value = res.data.total
    } else {
      ElMessage.error(res.message || 'Failed to load invoices')
    }
  } catch (err: any) {
    ElMessage.error(err.response?.data?.message || err.message || 'Error loading invoices')
  } finally {
    loading.value = false
  }
}

function resetFilter() {
  filter.invoice_number = ''
  filter.client_name = ''
  filter.period = ''
  filter.page = 1
  loadInvoices()
}

async function viewInvoiceDetails(id: number) {
  detailDrawerVisible.value = true
  detailLoading.value = true
  activeInvoice.value = null
  try {
    const res = await invoiceService.getInvoiceById(id)
    if (res.status && res.data) {
      activeInvoice.value = res.data
    } else {
      ElMessage.error(res.message || 'Failed to fetch invoice details')
    }
  } catch (err: any) {
    ElMessage.error(err.response?.data?.message || err.message || 'Error loading invoice details')
  } finally {
    detailLoading.value = false
  }
}

function confirmDelete(row: Invoice) {
  ElMessageBox.confirm(
    `Are you sure you want to delete invoice "${row.invoice_number}" (${row.period})? This will soft-delete the invoice header and all frozen activity items.`,
    'Confirm Deletion',
    {
      confirmButtonText: 'Delete',
      cancelButtonText: 'Cancel',
      type: 'warning',
      confirmButtonClass: 'el-button--danger',
    }
  )
    .then(async () => {
      try {
        const res = await invoiceService.deleteInvoice(row.id)
        if (res.status) {
          ElMessage.success(`Invoice "${row.invoice_number}" deleted successfully`)
          loadInvoices()
        } else {
          ElMessage.error(res.message || 'Failed to delete invoice')
        }
      } catch (err: any) {
        ElMessage.error(err.response?.data?.message || err.message || 'Error deleting invoice')
      }
    })
    .catch(() => {})
}

function formatDate(dateStr?: string): string {
  if (!dateStr) return '-'
  try {
    const d = new Date(dateStr)
    if (isNaN(d.getTime())) return dateStr
    return d.toISOString().split('T')[0]
  } catch {
    return dateStr
  }
}

function formatNumber(val: number | null | undefined, precision = 0): string {
  if (val === null || val === undefined || isNaN(val)) return '0'
  return new Intl.NumberFormat('en-US', {
    minimumFractionDigits: precision,
    maximumFractionDigits: precision,
  }).format(val)
}

function formatChargeVal(val: any, currency = 'IDR'): string {
  if (val === null || val === undefined) return '-'
  if (typeof val === 'number') {
    return formatNumber(val, currency === 'USD' ? 2 : 0)
  }
  if (typeof val === 'object') {
    const c = val.Collect || 0
    const d = val.Delivery || 0
    return `C: ${formatNumber(c, currency === 'USD' ? 2 : 0)} / D: ${formatNumber(d, currency === 'USD' ? 2 : 0)}`
  }
  return String(val)
}

onMounted(() => {
  loadInvoices()
})
</script>

<style scoped>
.invoice-management {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.glass-panel {
  background: var(--bg-card);
  backdrop-filter: blur(16px);
  -webkit-backdrop-filter: blur(16px);
  border: 1px solid var(--border-color);
  border-radius: var(--card-radius, 12px);
  box-shadow: var(--card-shadow);
}

.filter-panel {
  padding: 20px;
}

.filter-header {
  margin-bottom: 16px;
}

.panel-title {
  display: flex;
  align-items: center;
  gap: 12px;
}

.title-icon {
  font-size: 28px;
  color: var(--accent-primary, var(--el-color-primary));
  background: var(--bg-pill, rgba(99, 102, 241, 0.1));
  padding: 8px;
  border-radius: 10px;
}

.panel-title h3 {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
  color: var(--text-primary, var(--el-text-color-primary));
}

.subtitle {
  margin: 4px 0 0 0;
  font-size: 13px;
  color: var(--text-secondary, var(--el-text-color-secondary));
}

.filter-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr)) auto;
  gap: 16px;
  align-items: flex-end;
}

.filter-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.filter-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary, var(--el-text-color-regular));
}

.filter-actions {
  display: flex;
  gap: 10px;
}

.table-panel {
  padding: 20px;
}

.table-header-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.table-title {
  font-size: 15px;
  display: flex;
  align-items: center;
  color: var(--text-primary, var(--el-text-color-primary));
}

.pagination-wrapper {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.meta-summary-cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 12px;
  margin-bottom: 14px;
}

.meta-card {
  padding: 12px 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  background: var(--bg-box, rgba(255, 255, 255, 0.03));
  border: 1px solid var(--border-color);
  border-radius: 10px;
}

.meta-card .label {
  font-size: 11px;
  color: var(--text-secondary, var(--el-text-color-secondary));
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.meta-card .val {
  font-size: 14px;
  color: var(--text-primary, var(--el-text-color-primary));
}

.frozen-footer-panel {
  background: var(--bg-box, rgba(255, 255, 255, 0.03));
  border: 1px solid var(--border-color);
  border-radius: 10px;
}

.breakdown-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
}

.breakdown-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.breakdown-item .b-label {
  font-size: 11px;
  color: var(--text-secondary, var(--el-text-color-secondary));
}

.breakdown-item .b-val {
  font-size: 13px;
  color: var(--text-primary, var(--el-text-color-primary));
}

.charges-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.font-mono {
  font-family: var(--font-mono, 'JetBrains Mono', Consolas, Monaco, monospace);
}

.font-bold {
  font-weight: 700;
}

.text-primary {
  color: var(--accent-primary, var(--el-color-primary));
}

.text-success {
  color: var(--success, var(--el-color-success));
}

.text-warning {
  color: var(--warning, #f59e0b);
}

.text-secondary {
  color: var(--text-secondary, var(--el-text-color-secondary));
}

:deep(.invoice-detail-drawer .el-drawer__body) {
  background-color: var(--bg-primary);
  color: var(--text-primary);
}

:deep(.invoice-detail-drawer .el-drawer__header) {
  margin-bottom: 0;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--border-color);
  color: var(--text-primary);
}
</style>
