<template>
  <div class="proforma-management">
    <!-- Filter Panel -->
    <div class="glass-panel filter-panel">
      <div class="filter-header">
        <div class="panel-title">
          <el-icon class="title-icon">
            <DocumentChecked />
          </el-icon>
          <div>
            <h3>Generate Proforma Invoice</h3>
            <p class="subtitle">Aggregate cargo activities and compute dynamic quotation pricing matrix</p>
          </div>
        </div>
      </div>

      <div class="filter-grid" :class="{ 'filter-grid-with-client': isBrinksCHSelected }">
        <div class="filter-item">
          <label class="filter-label">Bill To / Client <span class="required">*</span></label>
          <el-select v-model="filter.bill_to_1" placeholder="Select Bill To..." clearable filterable
            :loading="billToLoading" tabindex="1" class="full-width"
            @change="handleBillToChange" @clear="handleBillToClear">
            <el-option v-for="b in billToOptions" :key="b" :label="b" :value="b" />
          </el-select>
        </div>

        <div v-if="isBrinksCHSelected" class="filter-item">
          <label class="filter-label">Client (Name)</label>
          <el-select v-model="filter.client_id" placeholder="All Clients (Optional)" clearable filterable remote
            :remote-method="handleBrinksClientSearch" :loading="clientLoading" tabindex="1" class="full-width"
            @change="handleBrinksClientChange" @clear="handleBrinksClientClear">
            <el-option v-for="c in clients" :key="c.client_id" :label="c.nama" :value="c.client_id" />
            <template #footer>
              <div class="select-pagination">
                <el-button size="small" text :disabled="clientPage <= 1 || clientLoading"
                  @click.stop="prevClientPage">
                  <el-icon>
                    <ArrowLeft />
                  </el-icon>
                </el-button>
                <span class="pagination-info">
                  Page {{ clientPage }} / {{ totalClientPages }} ({{ clientTotal }})
                </span>
                <el-button size="small" text
                  :disabled="clientPage >= totalClientPages || clientLoading"
                  @click.stop="nextClientPage">
                  <el-icon>
                    <ArrowRight />
                  </el-icon>
                </el-button>
              </div>
            </template>
          </el-select>
        </div>

        <div class="filter-item filter-item-daterange">
          <label class="filter-label">Period Due Date Range <span class="required">*</span></label>
          <el-date-picker v-model="dateRange" type="daterange" :unlink-panels="true" :single-panel="isMobile"
            range-separator="to" start-placeholder="Start due date" end-placeholder="End due date"
            value-format="YYYY-MM-DD" format="YYYY-MM-DD" :shortcuts="isMobile ? [] : dateShortcuts" style="width: 100%"
            tabindex="2" :disabled-date="disabledDate" @calendar-change="onCalendarChange"
            @visible-change="onPickerVisibleChange" @change="handleDateRangeChange" />
        </div>

        <div class="filter-item">
          <label class="filter-label">Shipment</label>
          <el-select v-model="filter.shipment" placeholder="Select shipment..." class="full-width" tabindex="3">
            <el-option label="Domestic" value="domestic" />
            <el-option label="Import" value="import" />
            <el-option label="Export" value="export" />
          </el-select>
        </div>

        <div class="filter-item">
          <label class="filter-label">Commodity</label>
          <el-select v-model="filter.commodity" multiple collapse-tags collapse-tags-tooltip filterable clearable
            placeholder="All Commodities" :loading="commodityLoading" class="full-width" tabindex="4">
            <el-option v-for="item in commodityOptions" :key="item.nama" :label="item.nama" :value="item.nama" />
          </el-select>
        </div>

        <div v-if="!isClientKmkOrJisdor" class="filter-item">
          <label class="filter-label">Exchange Rate (USD to IDR)</label>
          <el-input-number v-model="filter.exchange_rate" :min="1" :step="50" :precision="0" controls-position="right"
            style="width: 100%" tabindex="4" />
        </div>

        <div v-if="hasInvoicedComponents" class="filter-item">
          <label class="filter-label">Invoice Status</label>
          <el-select v-model="filter.invoice_status" placeholder="Select status..." class="full-width" tabindex="4"
            @change="handleInvoiceStatusChange">
            <el-option label="Uninvoiced Only" value="uninvoiced" />
            <el-option label="All Activities" value="all" />
            <el-option label="Invoiced Only" value="invoiced" />
          </el-select>
        </div>

        <div class="filter-actions">
          <el-button type="primary" :loading="loading" :disabled="loading || !isOnline" class="generate-btn" tabindex="5" @click="handleGenerate">
            <el-icon>
              <Cpu />
            </el-icon>
            &nbsp;Generate Proforma
          </el-button>
          <el-button plain tabindex="6" @click="resetFilter">
            <el-icon>
              <Refresh />
            </el-icon>
            Reset
          </el-button>
        </div>
      </div>
    </div>

    <!-- Active Metadata & Toolbar (when data exists) -->
    <div v-if="proformaResult" class="meta-toolbar glass-panel">
      <div class="meta-chips">
        <div class="meta-item">
          <span class="meta-label">Client:</span>
          <span class="meta-val font-bold">{{ proformaResult.client_name }}</span>
        </div>
        <div class="meta-item">
          <span class="meta-label">Due Date Period:</span>
          <span class="meta-val font-mono">{{ proformaResult.start_date }} &rarr; {{ proformaResult.due_date }}</span>
        </div>
        <div class="meta-item">
          <span class="meta-label">Kurs / Rate:</span>
          <el-tag size="small" type="success" effect="dark" round>
            {{ proformaResult.kurs_type.toUpperCase() }}: Rp {{ formatNumber(proformaResult.exchange_rate) }}
          </el-tag>
        </div>
        <div class="meta-item">
          <span class="meta-label">Activities Found:</span>
          <el-tag size="small" type="primary" effect="plain" round>
            {{ proformaResult.rows.length }} Records
            <template v-if="hasInvoicedComponents">
              ({{ proformaResult.uninvoiced_count || 0 }} Uninvoiced, {{ proformaResult.invoiced_count || 0 }} Invoiced)
            </template>
          </el-tag>
        </div>
      </div>

      <div class="toolbar-actions">
        <el-radio-group v-if="hasInvoicedComponents" v-model="filter.invoice_status" size="small"
          style="margin-right: 8px;" @change="handleInvoiceStatusChange">
          <el-radio-button value="uninvoiced">Uninvoiced ({{ proformaResult.uninvoiced_count || 0 }})</el-radio-button>
          <el-radio-button value="all">All ({{ (proformaResult.uninvoiced_count || 0) + (proformaResult.invoiced_count || 0) }})</el-radio-button>
          <el-radio-button value="invoiced">Invoiced ({{ proformaResult.invoiced_count || 0 }})</el-radio-button>
        </el-radio-group>

        <el-tag v-if="proformaResult" size="default" :type="proformaResult.currency === 'USD' ? 'success' : 'warning'"
          effect="dark" style="margin-right: 8px; font-weight: bold;">
          Currency: {{ proformaResult.currency }}
        </el-tag>

        <el-button v-if="canCreateInvoice" type="primary" size="small" :disabled="selectedActivityIds.length === 0 || !isOnline"
          style="margin-right: 8px;" @click="openGenerateInvoiceDialog">
          <el-icon>
            <Tickets />
          </el-icon>
          &nbsp;Generate Invoice ({{ selectedActivityIds.length }})
        </el-button>

        <el-button type="success" plain size="small" :loading="downloadingExcel" :disabled="downloadingExcel || !isOnline" @click="exportToExcel">
          <el-icon>
            <Download />
          </el-icon>
          Download Excel
        </el-button>
      </div>
    </div>

    <!-- Warnings Alert Banner (e.g. Missing Exchange Rates or Expired Quotations) -->
    <el-alert v-if="proformaResult && proformaResult.warnings && proformaResult.warnings.length > 0" type="warning"
      show-icon :closable="true" class="glass-panel proforma-warning-alert" style="margin-bottom: 20px;">
      <template #title>
        <span class="font-bold">Proforma Warnings & Notices ({{ proformaResult.warnings.length }} warning{{
          proformaResult.warnings.length > 1 ? 's' : '' }})</span>
      </template>
      <ul style="margin: 6px 0 0 18px; padding: 0; font-size: 13px; line-height: 1.6;">
        <li v-for="(w, wIdx) in proformaResult.warnings" :key="wIdx">{{ w }}</li>
      </ul>
    </el-alert>

    <!-- Unified Proforma Invoice Table -->
    <div v-if="proformaResult" class="glass-panel table-panel"
      :class="{ 'idr-panel': proformaResult.currency === 'IDR' }">
      <div class="table-banner" :class="proformaResult.currency === 'IDR' ? 'idr-banner' : 'usd-banner'">
        <div class="banner-title">
          <el-icon>
            <Coin v-if="proformaResult.currency === 'USD'" />
            <Money v-else />
          </el-icon>
          <span>Proforma Invoice ({{ proformaResult.currency }}) - Currency Unit: {{ proformaResult.currency }}</span>
          <span v-if="proformaResult.currency === 'USD' && proformaResult.exchange_rate">
            &bull; Kurs: Rp {{ formatNumber(proformaResult.exchange_rate) }}
          </span>
        </div>
        <div class="banner-tag">
          Grand Total:
          <span class="font-mono font-bold">
            {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(finalTotal, proformaResult.currency ===
              'USD' ? 2 : 0) }}
          </span>
          <span v-if="proformaResult.currency === 'USD'" class="text-secondary"
            style="margin-left: 8px; font-size: 12px;">
            (Rp {{ formatNumber(finalTotalIDR, 0) }})
          </span>
        </div>
      </div>

      <div class="horizontal-scroll-wrapper">
        <table class="proforma-table" :class="proformaResult.currency === 'IDR' ? 'idr-theme' : 'usd-theme'">
          <thead>
            <!-- Level 1 Super Headers (Only shown when mixed VAT categories exist) -->
            <tr v-if="isMixedVAT" class="super-header-row">
              <th :colspan="canCreateInvoice ? 9 : 8" class="th-activity-group">CARGO ACTIVITY DETAILS</th>
              <th v-if="vat11Cols.length > 0" :colspan="getVATColsColspan(vat11Cols)" class="th-vat-group vat-11">
                INVOICE (VAT 1,1%)
              </th>
              <th v-if="vatStandardCols.length > 0" :colspan="getVATColsColspan(vatStandardCols)"
                class="th-vat-group vat-standard">
                INVOICE (VAT 11%)
              </th>
              <th v-if="noVATCols.length > 0" :colspan="getVATColsColspan(noVATCols)" class="th-vat-group vat-novat">
                INVOICE (Non VAT)
              </th>
              <th class="th-total-group">TOTAL</th>
            </tr>

            <!-- Level 2 Column Headers -->
            <tr class="sub-header-row">
              <th v-if="canCreateInvoice" class="col-check" :rowspan="hasTripCol ? 2 : 1"
                style="width: 44px; text-align: center;">
                <el-checkbox :disabled="selectableRows.length === 0" :model-value="isAllActivitiesSelected"
                  :indeterminate="isActivitiesIndeterminate" @change="toggleSelectAllActivities" />
              </th>
              <th class="col-seq" :rowspan="hasTripCol ? 2 : 1">No.</th>
              <th class="col-inst" :rowspan="hasTripCol ? 2 : 1">Instruction No.</th>
              <th class="col-or" :rowspan="hasTripCol ? 2 : 1">OR Number</th>
              <th class="col-commodity" :rowspan="hasTripCol ? 2 : 1">Commodity</th>
              <th class="col-route" :rowspan="hasTripCol ? 2 : 1">Route (From &rarr; To)</th>
              <th class="col-dates" :rowspan="hasTripCol ? 2 : 1">Date Trip</th>
              <th class="col-weight" :rowspan="hasTripCol ? 2 : 1">{{ weightHeaderLabel }}</th>
              <th class="col-val" :rowspan="hasTripCol ? 2 : 1">Value ({{ proformaResult.currency }})</th>

              <!-- Dynamic VAT 1.1% Columns -->
              <th v-for="col in vat11Cols" :key="'vat11-' + col" class="col-charge"
                :class="{ 'vat-11-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Dynamic VAT 11% Columns -->
              <th v-for="col in vatStandardCols" :key="'vatstd-' + col" class="col-charge"
                :class="{ 'vat-standard-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Dynamic Non VAT Columns -->
              <th v-for="col in noVATCols" :key="'novat-' + col" class="col-charge"
                :class="{ 'vat-novat-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Row Total Column -->
              <th class="col-row-total" :rowspan="hasTripCol ? 2 : 1">TOTAL ({{ proformaResult.currency }})</th>
            </tr>

            <!-- Level 3 Sub-columns for per_trip charges (Collect / Delivery) -->
            <tr v-if="hasTripCol" class="sub-header-subrow">
              <template v-for="col in vat11Cols" :key="'sub-vat11-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
              <template v-for="col in vatStandardCols" :key="'sub-vatstd-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
              <template v-for="col in noVATCols" :key="'sub-novat-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-novat-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-novat-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in pagedRows" :key="'row-' + row.activity_id" class="data-row"
              :class="{ 'is-invoiced-row': row.is_invoiced, 'is-unchecked-excluded': isRowExcludedFromSummary(row) }">
              <td v-if="canCreateInvoice" class="text-center" style="width: 44px;">
                <el-checkbox v-if="isRowSelectable(row)" :model-value="selectedActivityIdSet.has(row.activity_id)"
                  @change="(val: boolean) => toggleActivitySelect(row.activity_id, val)" />
                <el-tooltip v-else-if="row.is_invoiced"
                  :content="`Already Invoiced: ${row.invoice_number || 'INV'}`" placement="top">
                  <div class="invoiced-col-cell">
                    <el-checkbox :model-value="false" disabled />
                    <el-icon class="text-success invoiced-icon">
                      <CircleCheckFilled />
                    </el-icon>
                  </div>
                </el-tooltip>
                <el-tooltip v-else-if="row.is_expired_route"
                  :content="row.expired_warning || 'Quotation expired - cannot be invoiced'" placement="top">
                  <el-icon class="text-warning" style="font-size: 16px; vertical-align: middle;">
                    <WarningFilled />
                  </el-icon>
                </el-tooltip>
              </td>
              <td class="text-center font-mono">
                {{ tablePageSize === -1 ? idx + 1 : (tablePage - 1) * tablePageSize + idx + 1 }}
              </td>
              <td class="font-mono font-bold">
                {{ row.instruction_no }}
                <el-tag v-if="row.is_invoiced" size="small" type="success" effect="plain" class="invoiced-tag">
                  <el-icon style="margin-right: 2px;"><Tickets /></el-icon>
                  {{ row.invoice_number || 'Invoiced' }}
                </el-tag>
              </td>
              <td class="font-mono text-secondary">
                <span v-if="!row._orNumbers || row._orNumbers.length === 0">-</span>
                <span v-else-if="row._orNumbers.length <= 3">{{ row._orNumbers.join(', ') }}</span>
                <span v-else class="or-cell-collapsed">
                  {{ row._orNumbers.slice(0, 3).join(', ') }}
                  <el-button type="primary" link size="small" class="or-more-btn font-mono"
                    @click.stop="openOrNumbersModal(row)">
                    +{{ row._orNumbers.length - 3 }} more
                  </el-button>
                </span>
              </td>
              <td class="text-center">
                <el-tag v-if="row.category || row.commodity" size="small" type="info" effect="plain"
                  class="commodity-tag">
                  {{ row.category || row.commodity }}
                </el-tag>
                <span v-else class="text-secondary">-</span>
              </td>
              <td>
                <span class="route-badge" :class="{ 'route-expired-badge': row.is_expired_route }">
                  {{ row.from }} &rarr; {{ row.to }}
                </span>
                <div v-if="row.is_expired_route" class="expired-route-notice">
                  <el-tag size="small" type="danger" effect="plain" round style="font-size: 10px; margin-top: 2px;">
                    <el-icon style="margin-right: 2px;">
                      <Warning />
                    </el-icon>
                    Quotation Expired
                  </el-tag>
                </div>
              </td>
              <td class="font-mono text-secondary">
                {{ formatDate(row.start) }} - {{ formatDate(row.due) }}
              </td>
              <td class="text-right font-mono">
                <el-tooltip v-if="row.uom_warning" :content="row.uom_warning" placement="top">
                  <el-icon class="text-warning" style="font-size: 14px; vertical-align: middle; margin-right: 4px; cursor: help;">
                    <WarningFilled />
                  </el-icon>
                </el-tooltip>
                <el-popover
                  v-if="awbNoteSummaryMap.get(row.activity_id)"
                  trigger="click"
                  placement="top"
                  :width="360"
                >
                  <template #reference>
                    <el-icon
                      role="button"
                      tabindex="0"
                      :class="awbNoteSummaryMap.get(row.activity_id)!.isMatch ? 'text-primary' : 'text-danger'"
                      :title="awbNoteSummaryMap.get(row.activity_id)!.isMatch ? 'Gabungan AWB (Match)' : 'Gabungan AWB (Tidak Match)'"
                      style="font-size: 14px; vertical-align: middle; margin-right: 4px; cursor: pointer;"
                    >
                      <InfoFilled />
                    </el-icon>
                  </template>
                  <div>
                    <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px;">
                      <span class="font-mono" style="font-weight: 600; font-size: 12px;">
                        AWB: {{ row.awb_smu || '-' }}
                      </span>
                      <el-tag size="small" :type="awbNoteSummaryMap.get(row.activity_id)!.isMatch ? 'success' : 'danger'" effect="light">
                        {{ awbNoteSummaryMap.get(row.activity_id)!.isMatch ? 'Match' : 'Tidak Match' }}
                      </el-tag>
                    </div>
                    <el-table :data="awbNoteSummaryMap.get(row.activity_id)!.rows" size="small" border style="width: 100%; margin-bottom: 8px;">
                      <el-table-column prop="instruction_no" label="Instruction No" min-width="150" />
                      <el-table-column prop="weight_display" label="Weight (Kg)" align="right" width="110" />
                    </el-table>
                    <div style="font-size: 12px; display: flex; flex-direction: column; gap: 2px;">
                      <div style="display: flex; justify-content: space-between;">
                        <span class="text-secondary">Total Gabungan:</span>
                        <span class="font-mono" style="font-weight: 600;">{{ awbNoteSummaryMap.get(row.activity_id)!.itemsTotalKg.toFixed(3) }} Kg</span>
                      </div>
                      <div style="display: flex; justify-content: space-between;">
                        <span class="text-secondary">Total Airline:</span>
                        <span class="font-mono" :class="awbNoteSummaryMap.get(row.activity_id)!.isMatch ? '' : 'text-danger'" style="font-weight: 600;">
                          {{ awbNoteSummaryMap.get(row.activity_id)!.airlineTotalDisplay }} Kg
                        </span>
                      </div>
                    </div>
                  </div>
                </el-popover>
                {{ formatWeight(row.chargeable_weight) }}
              </td>
              <td class="text-right font-mono">
                {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.charges?.value ??
                  (proformaResult.currency === 'USD' ? row.value_usd : row.value_usd * proformaResult.exchange_rate),
                  proformaResult.currency === 'USD' ? 2 : 0) }}
                <span v-if="shouldShowValasBadge(row)" class="pointer valas-badge"
                  :title="`Valas Details:\n${row.cur_amount}`">
                  Valas
                </span>
              </td>

              <!-- Dynamic VAT 1.1% Charge Values -->
              <template v-for="col in vat11Cols" :key="'val-vat11-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'), proformaResult.currency) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'), proformaResult.currency) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                  <div v-if="shouldShowInsuranceBadge(row, col)" class="insurance-cell-wrapper">
                    <span>{{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), proformaResult.currency) }}</span>
                    <el-tag size="small" type="warning" effect="dark" class="pointer insurance-badge"
                      @click.stop="openInsuranceModal(row)">
                      Detail
                    </el-tag>
                  </div>
                  <template v-else>
                    {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), proformaResult.currency) }}
                  </template>
                </td>
              </template>

              <!-- Dynamic VAT 11% Charge Values -->
              <template v-for="col in vatStandardCols" :key="'val-vatstd-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'), proformaResult.currency) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'), proformaResult.currency) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                  <div v-if="shouldShowInsuranceBadge(row, col)" class="insurance-cell-wrapper">
                    <span>{{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), proformaResult.currency) }}</span>
                    <el-tag size="small" type="warning" effect="dark" class="pointer insurance-badge"
                      @click.stop="openInsuranceModal(row)">
                      Detail
                    </el-tag>
                  </div>
                  <template v-else>
                    {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), proformaResult.currency) }}
                  </template>
                </td>
              </template>

              <!-- Dynamic Non VAT Charge Values -->
              <template v-for="col in noVATCols" :key="'val-novat-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'), proformaResult.currency) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'), proformaResult.currency) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                  <div v-if="shouldShowInsuranceBadge(row, col)" class="insurance-cell-wrapper">
                    <span>{{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), proformaResult.currency) }}</span>
                    <el-tag size="small" type="warning" effect="dark" class="pointer insurance-badge"
                      @click.stop="openInsuranceModal(row)">
                      Detail
                    </el-tag>
                  </div>
                  <template v-else>
                    {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), proformaResult.currency) }}
                  </template>
                </td>
              </template>

              <!-- Total per Activity Row -->
              <td class="text-right font-mono font-bold row-total-cell">
                {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.total, proformaResult.currency
                  ===
                  'USD' ? 2 : 0) }}
              </td>
            </tr>
          </tbody>
          <tfoot>
            <!-- Row 1: SubTotal in active currency -->
            <tr class="summary-row" :class="{ 'summary-has-vat': hasAnyVAT }">
              <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
              <td class="text-center font-bold">{{ hasAnyVAT ? `SubTotal (${proformaResult.currency})` :
                (`Total (${proformaResult.currency})`) }}</td>

              <template v-for="col in vat11Cols" :key="'tot-vat11-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(effectiveSummary.column_totals?.[col], 'Collect'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(effectiveSummary.column_totals?.[col], 'Delivery'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(effectiveSummary.column_totals?.[col]),
                    proformaResult.currency ===
                      'USD' ? 2 : 0) }}
                </td>
              </template>

              <template v-for="col in vatStandardCols" :key="'tot-vatstd-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(effectiveSummary.column_totals?.[col], 'Collect'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(effectiveSummary.column_totals?.[col], 'Delivery'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(effectiveSummary.column_totals?.[col]),
                    proformaResult.currency ===
                      'USD' ? 2 : 0) }}
                </td>
              </template>

              <template v-for="col in noVATCols" :key="'tot-novat-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(effectiveSummary.column_totals?.[col], 'Collect'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(effectiveSummary.column_totals?.[col], 'Delivery'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(effectiveSummary.column_totals?.[col]),
                    proformaResult.currency ===
                      'USD' ? 2 : 0) }}
                </td>
              </template>

              <td class="text-right font-mono font-bold grand-total-cell">
                {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(subtotal, proformaResult.currency
                  ===
                  'USD' ? 2 : 0) }}
              </td>
            </tr>

            <!-- Row 2: VAT 1.1% (when hasVAT1_1) -->
            <tr v-if="hasVAT1_1" class="calc-footer-row vat-row">
              <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
              <td class="text-center font-bold text-amber-600">VAT 1.1% ({{ proformaResult.currency }})</td>

              <template v-for="col in vat11Cols" :key="'vat11-val-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColVat1_1(col, 'Collect'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColVat1_1(col, 'Delivery'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatNumber(getColVat1_1(col), proformaResult.currency === 'USD' ? 2 : 0) }}
                </td>
              </template>

              <template v-for="col in vatStandardCols" :key="'vat11-vatstd-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-</td>
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-</td>
                </template>
                <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-
                </td>
              </template>

              <template v-for="col in noVATCols" :key="'vat11-novat-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                </template>
                <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
              </template>

              <td class="text-right font-mono font-bold text-amber-600">
                {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(vat1_1Amount,
                  proformaResult.currency
                    === 'USD' ? 2 : 0) }}
              </td>
            </tr>

            <!-- Row 3: VAT 11% (when hasVAT11) -->
            <tr v-if="hasVAT11" class="calc-footer-row vat-row">
              <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
              <td class="text-center font-bold text-sky-700">VAT 11% ({{ proformaResult.currency }})</td>

              <template v-for="col in vat11Cols" :key="'vatstd-vat11-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                </template>
                <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
              </template>

              <template v-for="col in vatStandardCols" :key="'vatstd-val-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold text-sky-700" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getColVat11(col, 'Collect'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold text-sky-700" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getColVat11(col, 'Delivery'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold text-sky-700"
                  :class="{ 'vat-standard-bg': isMixedVAT }">
                  {{ formatNumber(getColVat11(col), proformaResult.currency === 'USD' ? 2 : 0) }}
                </td>
              </template>

              <template v-for="col in noVATCols" :key="'vatstd-novat-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                  <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                </template>
                <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
              </template>

              <td class="text-right font-mono font-bold text-sky-700">
                {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(vat11Amount,
                  proformaResult.currency
                    === 'USD' ? 2 : 0) }}
              </td>
            </tr>

            <!-- Row 4: Total (when hasAnyVAT) -->
            <tr v-if="hasAnyVAT" class="calc-footer-row total-row">
              <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
              <td class="text-center font-bold text-primary">Total ({{ proformaResult.currency }})</td>

              <template v-for="col in vat11Cols" :key="'totcol-vat11-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColTotal1_1(col, 'Collect'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColTotal1_1(col, 'Delivery'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatNumber(getColTotal1_1(col), proformaResult.currency === 'USD' ? 2 : 0) }}
                </td>
              </template>

              <template v-for="col in vatStandardCols" :key="'totcol-vatstd-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getColTotal11(col, 'Collect'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getColTotal11(col, 'Delivery'), proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold text-primary"
                  :class="{ 'vat-standard-bg': isMixedVAT }">
                  {{ formatNumber(getColTotal11(col), proformaResult.currency === 'USD' ? 2 : 0) }}
                </td>
              </template>

              <template v-for="col in noVATCols" :key="'totcol-novat-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-novat-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals?.[col], 'Collect'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                  <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-novat-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals?.[col], 'Delivery'),
                      proformaResult.currency === 'USD' ? 2 : 0) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold text-primary" :class="{ 'vat-novat-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals?.[col]),
                    proformaResult.currency ===
                      'USD' ? 2 : 0) }}
                </td>
              </template>

              <td class="text-right font-mono font-bold text-primary">
                {{ proformaResult.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(finalTotal, proformaResult.currency
                  ===
                  'USD' ? 2 : 0) }}
              </td>
            </tr>

            <!-- Dual Footer: Converted IDR (when currency is USD) -->
            <template v-if="proformaResult.currency === 'USD'">
              <tr class="summary-row idr-footer-row" :class="{ 'summary-has-vat': hasAnyVAT }">
                <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-emerald-600">
                  {{ hasAnyVAT ? 'SubTotal' : 'Total' }} (IDR @ Rp {{ formatNumber(proformaResult.exchange_rate) }})
                </td>

                <template v-for="col in vat11Cols" :key="'idr-tot-vat11-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-emerald-600">
                      {{ formatNumber(getColSubtotalIDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-emerald-600">
                      {{ formatNumber(getColSubtotalIDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-emerald-600">
                    {{ formatNumber(getColSubtotalIDR(col), 0) }}
                  </td>
                </template>

                <template v-for="col in vatStandardCols" :key="'idr-tot-vatstd-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-emerald-600">
                      {{ formatNumber(getColSubtotalIDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-emerald-600">
                      {{ formatNumber(getColSubtotalIDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-emerald-600">
                    {{ formatNumber(getColSubtotalIDR(col), 0) }}
                  </td>
                </template>

                <template v-for="col in noVATCols" :key="'idr-tot-novat-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-emerald-600">
                      {{ formatNumber(getColSubtotalIDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-emerald-600">
                      {{ formatNumber(getColSubtotalIDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-emerald-600">
                    {{ formatNumber(getColSubtotalIDR(col), 0) }}
                  </td>
                </template>

                <td class="text-right font-mono font-bold grand-total-cell text-emerald-600">
                  Rp {{ formatNumber(subtotalIDR, 0) }}
                </td>
              </tr>

              <!-- Row IDR-2: VAT 1.1% IDR -->
              <tr v-if="hasVAT1_1" class="calc-footer-row vat-row idr-footer-row">
                <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-amber-600">VAT 1.1% (IDR)</td>

                <template v-for="col in vat11Cols" :key="'idr-vat11-val-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-amber-600">
                      {{ formatNumber(getColVat1_1IDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-amber-600">
                      {{ formatNumber(getColVat1_1IDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-amber-600">
                    {{ formatNumber(getColVat1_1IDR(col), 0) }}
                  </td>
                </template>

                <template v-for="col in vatStandardCols" :key="'idr-vat11-vatstd-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-center font-mono text-secondary">-</td>
                    <td class="text-center font-mono text-secondary">-</td>
                  </template>
                  <td v-else class="text-center font-mono text-secondary">-</td>
                </template>

                <template v-for="col in noVATCols" :key="'idr-vat11-novat-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-center font-mono text-secondary">-</td>
                    <td class="text-center font-mono text-secondary">-</td>
                  </template>
                  <td v-else class="text-center font-mono text-secondary">-</td>
                </template>

                <td class="text-right font-mono font-bold text-amber-600">
                  Rp {{ formatNumber(vat1_1InIDR, 0) }}
                </td>
              </tr>

              <!-- Row IDR-3: VAT 11% IDR -->
              <tr v-if="hasVAT11" class="calc-footer-row vat-row idr-footer-row">
                <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-sky-700">VAT 11% (IDR)</td>

                <template v-for="col in vat11Cols" :key="'idr-vatstd-vat11-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-center font-mono text-secondary">-</td>
                    <td class="text-center font-mono text-secondary">-</td>
                  </template>
                  <td v-else class="text-center font-mono text-secondary">-</td>
                </template>

                <template v-for="col in vatStandardCols" :key="'idr-vatstd-val-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-sky-700">
                      {{ formatNumber(getColVat11IDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-sky-700">
                      {{ formatNumber(getColVat11IDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-sky-700">
                    {{ formatNumber(getColVat11IDR(col), 0) }}
                  </td>
                </template>

                <template v-for="col in noVATCols" :key="'idr-vatstd-novat-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-center font-mono text-secondary">-</td>
                    <td class="text-center font-mono text-secondary">-</td>
                  </template>
                  <td v-else class="text-center font-mono text-secondary">-</td>
                </template>

                <td class="text-right font-mono font-bold text-sky-700">
                  Rp {{ formatNumber(vat11InIDR, 0) }}
                </td>
              </tr>

              <!-- Row IDR-4: Total IDR (when hasAnyVAT) -->
              <tr v-if="hasAnyVAT" class="calc-footer-row total-row idr-footer-row">
                <td :colspan="canCreateInvoice ? 8 : 7" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-primary">Total (IDR)</td>

                <template v-for="col in vat11Cols" :key="'idr-totcol-vat11-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary">
                      {{ formatNumber(getColTotal1_1IDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary">
                      {{ formatNumber(getColTotal1_1IDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary">
                    {{ formatNumber(getColTotal1_1IDR(col), 0) }}
                  </td>
                </template>

                <template v-for="col in vatStandardCols" :key="'idr-totcol-vatstd-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary">
                      {{ formatNumber(getColTotal11IDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary">
                      {{ formatNumber(getColTotal11IDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary">
                    {{ formatNumber(getColTotal11IDR(col), 0) }}
                  </td>
                </template>

                <template v-for="col in noVATCols" :key="'idr-totcol-novat-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary">
                      {{ formatNumber(getColSubtotalIDR(col, 'Collect'), 0) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary">
                      {{ formatNumber(getColSubtotalIDR(col, 'Delivery'), 0) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary">
                    {{ formatNumber(getColSubtotalIDR(col), 0) }}
                  </td>
                </template>

                <td class="text-right font-mono font-bold text-primary">
                  Rp {{ formatNumber(finalTotalIDR, 0) }}
                </td>
              </tr>
            </template>
          </tfoot>
        </table>
      </div>

      <!-- Pagination Footer -->
      <div v-if="proformaResult && proformaResult.rows.length > 0" class="pagination-footer">
        <div class="pagination-summary">
          Showing
          <span class="font-bold font-mono">
            {{ tablePageSize === -1 ? 1 : ((tablePage - 1) * tablePageSize) + 1 }}
          </span>
          to
          <span class="font-bold font-mono">
            {{ tablePageSize === -1 ? proformaResult.rows.length : Math.min(tablePage * tablePageSize,
              proformaResult.rows.length) }}
          </span>
          of
          <span class="font-bold font-mono">{{ proformaResult.rows.length }}</span>
          activities
        </div>
        <el-pagination v-model:current-page="tablePage" v-model:page-size="tablePageSize" :page-sizes="[25, 50, -1]"
          :layout="paginationLayout" :total="proformaResult.rows.length" background size="small"
          popper-class="proforma-sizes-popper" :class="{ 'is-all-selected': tablePageSize === -1 }" />
      </div>
    </div>

    <!-- Empty State Guide -->
    <div v-if="!proformaResult && !loading" class="empty-guide-panel glass-panel">
      <el-empty description="Select a Client and date range above, then click 'Generate Proforma' to compute charges">
        <template #image>
          <div class="empty-icon-wrapper">
            <el-icon :size="64" class="empty-hero-icon">
              <DocumentChecked />
            </el-icon>
          </div>
        </template>
      </el-empty>
    </div>

    <!-- Generate Invoice Popup Modal -->
    <el-dialog v-model="invoiceDialogVisible" title="Generate Invoice" width="540px" destroy-on-close
      class="custom-invoice-dialog">
      <div v-loading="invoiceSubmitting" class="invoice-dialog-content">
        <div class="invoice-summary-preview"
          style="padding: 12px 16px; margin-bottom: 16px; background: var(--bg-box, rgba(0, 0, 0, 0.04)); border: 1px solid var(--border-color); border-radius: 8px;">
          <div style="display: flex; justify-content: space-between; margin-bottom: 6px;">
            <span style="font-size: 12px; color: var(--el-text-color-secondary);">Bill To:</span>
            <span class="font-bold" style="font-size: 13px;">{{ filter.bill_to_1 || '-' }}</span>
          </div>
          <div v-if="selectedClient || (filter.client_id && filter.client_name)" style="display: flex; justify-content: space-between; margin-bottom: 6px;">
            <span style="font-size: 12px; color: var(--el-text-color-secondary);">Client:</span>
            <span class="font-bold" style="font-size: 13px;">{{ selectedClient?.nama || filter.client_name }}</span>
          </div>
          <div style="display: flex; justify-content: space-between; margin-bottom: 6px;">
            <span style="font-size: 12px; color: var(--el-text-color-secondary);">Due Date Range:</span>
            <span class="font-mono text-secondary" style="font-size: 12px;">{{ proformaResult?.start_date }} &rarr; {{
              proformaResult?.due_date }}</span>
          </div>
          <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px;">
            <span style="font-size: 12px; color: var(--el-text-color-secondary);">Activities Selected:</span>
            <el-tag size="small" type="primary" effect="dark" round>
              {{ selectedActivityIds.length }} of {{ selectableRows.length }} Activities
            </el-tag>
          </div>
          <div
            style="display: flex; justify-content: space-between; align-items: center; margin-top: 8px; border-top: 1px dashed var(--border-color); padding-top: 8px;">
            <span style="font-size: 12px; font-weight: 600; color: var(--el-text-color-primary);">Estimated Invoice
              Total:</span>
            <span class="font-mono font-bold text-primary" style="font-size: 15px;">
              {{ proformaResult?.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(selectedEstimatedTotal,
                proformaResult?.currency === 'USD' ? 2 : 0) }}
            </span>
          </div>
        </div>

        <el-form label-position="top">
          <el-form-item v-if="isBrinksCHSelected" label="Client (Specific Entity)" required>
            <el-select v-model="filter.client_id" placeholder="Select client..." filterable style="width: 100%"
              @change="handleBrinksClientChange">
              <el-option v-for="c in clients" :key="c.client_id" :label="c.nama" :value="c.client_id" />
            </el-select>
          </el-form-item>

          <el-form-item label="Invoice Number" required>
            <el-input v-model="invoiceForm.invoice_number" placeholder="e.g. INV/2026/06/001" tabindex="1" />
          </el-form-item>

          <el-form-item label="Period" required>
            <el-input v-model="invoiceForm.period" placeholder="e.g. Juni 2026" tabindex="2" />
          </el-form-item>
        </el-form>
      </div>

      <template #footer>
        <div class="dialog-footer" style="display: flex; justify-content: flex-end; gap: 10px;">
          <el-button :disabled="invoiceSubmitting" @click="invoiceDialogVisible = false">Cancel</el-button>
          <el-button type="primary" :loading="invoiceSubmitting"
            :disabled="!invoiceForm.invoice_number || !invoiceForm.period || selectedActivityIds.length === 0 || (isBrinksCHSelected && !filter.client_id) || !isOnline"
            @click="submitGenerateInvoice">
            <el-icon>
              <Tickets />
            </el-icon>
            &nbsp;Generate
          </el-button>
        </div>
      </template>
    </el-dialog>

    <!-- Singleton Modal: OR Numbers List -->
    <el-dialog v-model="orModalVisible" title="Official Receipt (OR) Numbers" width="440px" destroy-on-close
      append-to-body class="or-numbers-dialog">
      <div v-if="activeOrRow" class="or-modal-body">
        <div class="or-modal-header">
          <span class="text-secondary font-mono" style="font-size: 13px;">
            Instruction #{{ activeOrRow.instruction_no }} (Total {{ activeOrRow._orNumbers?.length || 0 }})
          </span>
          <el-button size="small" plain type="primary"
            @click="copyToClipboard((activeOrRow._orNumbers || []).join('\n'))">
            Copy All
          </el-button>
        </div>
        <div class="or-tags-scroll">
          <span v-for="(orNum, oIdx) in activeOrRow._orNumbers" :key="oIdx" class="or-tag font-mono pointer"
            title="Click to copy" @click="copyToClipboard(orNum)">
            {{ orNum }}
          </span>
        </div>
      </div>
      <template #footer>
        <div style="display: flex; justify-content: flex-end;">
          <el-button @click="orModalVisible = false">Close</el-button>
        </div>
      </template>
    </el-dialog>

    <!-- Singleton Modal: Insurance Breakdown -->
    <el-dialog v-model="insuranceModalVisible" title="Insurance Calculation Breakdown" width="640px" destroy-on-close
      append-to-body class="insurance-breakdown-dialog">
      <div v-if="activeInsuranceRow" class="insurance-modal-body">
        <div class="insurance-modal-subtitle">
          Activity Instruction: <strong class="font-mono">#{{ activeInsuranceRow.instruction_no }}</strong>
          &bull; Currency: <strong class="font-mono">{{ proformaResult?.currency }}</strong>
        </div>

        <table class="insurance-modal-table">
          <thead>
            <tr>
              <th class="text-left">Cur</th>
              <th class="text-right">Amount</th>
              <th class="text-right">Exchange Rate</th>
              <th class="text-right">Amount (IDR)</th>
              <th class="text-center">Rate</th>
              <th class="text-right">Insurance (IDR)</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(ins, insIdx) in activeInsuranceRow.insurance_details" :key="insIdx">
              <td class="font-bold">{{ ins.currency_code }}</td>
              <td class="text-right font-mono">{{ formatNumber(ins.amount, 2) }}</td>
              <td class="text-right font-mono">{{ formatNumber(ins.exchange_rate, 0) }}</td>
              <td class="text-right font-mono">{{ formatNumber(ins.amount_idr, 0) }}</td>
              <td class="text-center font-mono font-bold">{{ formatInsuranceRate(ins.insurance_rate) }}%</td>
              <td class="text-right font-mono font-bold text-amber-600">{{ formatNumber(ins.insurance_amount_idr, 0) }}
              </td>
            </tr>
          </tbody>
          <tfoot>
            <tr>
              <td colspan="5" class="font-bold text-right">Total Insurance (IDR):</td>
              <td class="text-right font-mono font-bold text-amber-600">
                Rp {{formatNumber(activeInsuranceRow.insurance_details?.reduce((s, d) => s + (d.insurance_amount_idr ||
                  0),
                  0) || 0, 0)}}
              </td>
            </tr>
          </tfoot>
        </table>
      </div>
      <template #footer>
        <div style="display: flex; justify-content: flex-end;">
          <el-button @click="insuranceModalVisible = false">Close</el-button>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import axios from 'axios'
import { ElMessage, ElNotification } from 'element-plus'
import {
  DocumentChecked,
  Cpu,
  Refresh,
  Coin,
  Money,
  Download,
  Tickets,
  CircleCheckFilled,
  WarningFilled,
  InfoFilled,
} from '@element-plus/icons-vue'
import { clientService } from '@/services/client.service'
import { proformaService } from '@/services/proforma.service'
import { commodityService } from '@/services/commodity.service'
import { invoiceService } from '@/services/invoice.service'
import type { Commodity } from '@/types/commodity'
import { useQuerySync } from '@/composables/useQuerySync'
import { useResponsive } from '@/composables/useResponsive'
import { usePermissions } from '@/composables/usePermissions'
import { useOnline } from '@vueuse/core'
import { mulRound, mulCeil, addRound } from '@/utils/decimal'
import type { Client, ClientReferenceItem } from '@/types/client'
import type { AWBNotes, ProformaActivityRow, ProformaFilter, ProformaResult } from '@/types/proforma'

interface AWBNoteItemRow {
  instruction_no: string
  weight_kg: number
  weight_display: string
}

interface AWBNoteSummary {
  rows: AWBNoteItemRow[]
  itemsTotalKg: number
  airlineTotalKg: number
  airlineTotalDisplay: string
  isMatch: boolean
}

function getAWBNoteSummary(notes: AWBNotes | string | null | undefined): AWBNoteSummary | null {
  if (!notes) return null
  let parsed: AWBNotes | null = null
  if (typeof notes === 'string') {
    try {
      parsed = JSON.parse(notes) as AWBNotes
    } catch {
      return null
    }
  } else {
    parsed = notes
  }
  if (!parsed || !Array.isArray(parsed.items) || parsed.items.length === 0) {
    return null
  }
  const rows: AWBNoteItemRow[] = []
  let itemsTotalKg = 0
  for (const entry of parsed.items) {
    for (const [instructionNo, weightStr] of Object.entries(entry)) {
      const num = Number.parseFloat(weightStr)
      const safeNum = Number.isFinite(num) ? num : 0
      itemsTotalKg += safeNum
      rows.push({
        instruction_no: instructionNo,
        weight_kg: safeNum,
        weight_display: Number.isFinite(num) ? num.toFixed(3) : weightStr,
      })
    }
  }
  const airlineTotalNum = Number.parseFloat(parsed.total)
  const airlineTotalKg = Number.isFinite(airlineTotalNum) ? airlineTotalNum : 0
  const isMatch = Math.abs(itemsTotalKg - airlineTotalKg) < 0.001
  return {
    rows,
    itemsTotalKg,
    airlineTotalKg,
    airlineTotalDisplay: Number.isFinite(airlineTotalNum) ? airlineTotalNum.toFixed(3) : parsed.total,
    isMatch,
  }
}

const router = useRouter()
const { canWriteInvoice } = usePermissions()
const isOnline = useOnline()

// Props to support quick invocation from Cargo Activities
const props = withDefaults(
  defineProps<{
    initialClientId?: number | null
    initialClientName?: string
    initialStart?: string
    initialDue?: string
  }>(),
  {
    initialClientId: null,
    initialClientName: '',
    initialStart: '',
    initialDue: '',
  }
)

const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()
const { isMobile } = useResponsive()

const loading = ref(false)
const clients = ref<(Client | ClientReferenceItem)[]>([])
const clientLoading = ref(false)
const clientSearch = ref('')
const selectedClient = ref<Client | ClientReferenceItem | null>(null)
const clientPage = ref(1)
const clientTotal = ref(0)
const totalClientPages = computed(() => Math.max(1, Math.ceil(clientTotal.value / 10)))

const proformaResult = ref<ProformaResult | null>(null)

const awbNoteSummaryMap = computed(() => {
  const map = new Map<number, AWBNoteSummary>()
  const rows = proformaResult.value?.rows
  if (!rows) return map
  for (const row of rows) {
    const summary = getAWBNoteSummary(row.awb_notes)
    if (summary) {
      map.set(row.activity_id, summary)
    }
  }
  return map
})

// Client-side pagination state for high-volume rendering (>1,000 rows)
const tablePage = ref(1)
const tablePageSize = ref(25)

const isSinglePage = computed(() => {
  if (!proformaResult.value?.rows) return true
  if (tablePageSize.value === -1) return true
  return proformaResult.value.rows.length <= tablePageSize.value
})

const paginationLayout = computed(() => {
  if (isSinglePage.value) {
    return 'total, sizes'
  }
  return 'total, sizes, prev, pager, next, jumper'
})

const pagedRows = computed(() => {
  if (!proformaResult.value?.rows) return []
  if (tablePageSize.value === -1) return proformaResult.value.rows
  const start = (tablePage.value - 1) * tablePageSize.value
  return proformaResult.value.rows.slice(start, start + tablePageSize.value)
})

// Modal states for singletons (replacing thousands of dormant el-popovers)
const orModalVisible = ref(false)
const activeOrRow = ref<ProformaActivityRow | null>(null)

function openOrNumbersModal(row: ProformaActivityRow) {
  activeOrRow.value = row
  orModalVisible.value = true
}

const insuranceModalVisible = ref(false)
const activeInsuranceRow = ref<ProformaActivityRow | null>(null)

function openInsuranceModal(row: ProformaActivityRow) {
  activeInsuranceRow.value = row
  insuranceModalVisible.value = true
}

// Invoice Generation & Selection State
const selectedActivityIds = ref<number[]>([])
const selectedActivityIdSet = computed(() => new Set(selectedActivityIds.value))
const invoiceDialogVisible = ref(false)
const invoiceSubmitting = ref(false)
const invoiceForm = reactive({
  invoice_number: '',
  period: '',
})

function isRowSelectable(row: ProformaActivityRow | undefined | null): boolean {
  if (!row) return false
  if (row.is_invoiced) return false // Invoiced: cannot be selected for new invoice
  if (row.is_expired_route) return false // Quotation expired: cannot be selected for invoice
  const total = Number(row.total) || 0
  if (total <= 0) return false

  if (!row.charges || typeof row.charges !== 'object') return false

  const chargeKeys = Object.keys(row.charges)
  if (chargeKeys.length === 0) return false

  return chargeKeys.some((k) => getScalarChargeVal(row.charges[k]) > 0)
}

function isRowExcludedFromSummary(row: ProformaActivityRow | undefined | null): boolean {
  if (!row || !canCreateInvoice.value) return false
  return isRowSelectable(row) && !selectedActivityIdSet.value.has(row.activity_id)
}

const selectableRows = computed(() => {
  if (!proformaResult.value?.rows) return []
  return proformaResult.value.rows.filter(isRowSelectable)
})

const isAllActivitiesSelected = computed(() => {
  if (selectableRows.value.length === 0) return false
  return selectedActivityIds.value.length === selectableRows.value.length
})

const isActivitiesIndeterminate = computed(() => {
  const len = selectedActivityIds.value.length
  const total = selectableRows.value.length
  return len > 0 && len < total
})

const selectedEstimatedTotal = computed(() => {
  if (!proformaResult.value?.rows) return 0
  const selSet = selectedActivityIdSet.value
  return proformaResult.value.rows
    .filter((r) => selSet.has(r.activity_id))
    .reduce((acc, r) => acc + (r.total || 0), 0)
})

function toggleSelectAllActivities(val: any) {
  if (val && selectableRows.value.length > 0) {
    selectedActivityIds.value = selectableRows.value.map((r) => r.activity_id)
  } else {
    selectedActivityIds.value = []
  }
}

function toggleActivitySelect(activityId: number, val: any) {
  const isChecked = Boolean(val)
  const currentSet = new Set(selectedActivityIds.value)
  if (isChecked) {
    const row = proformaResult.value?.rows?.find((r) => r.activity_id === activityId)
    if (row && isRowSelectable(row)) {
      currentSet.add(activityId)
    }
  } else {
    currentSet.delete(activityId)
  }
  selectedActivityIds.value = Array.from(currentSet)
}

function isValidDateRange(startDateStr?: string, dueDateStr?: string): boolean {
  if (!startDateStr || !dueDateStr) return true
  const start = new Date(`${startDateStr}T00:00:00Z`)
  const due = new Date(`${dueDateStr}T00:00:00Z`)
  if (isNaN(start.getTime()) || isNaN(due.getTime())) return false
  const diffTime = due.getTime() - start.getTime()
  const diffDays = Math.round(diffTime / (1000 * 3600 * 24))
  return diffDays >= 0 && diffDays <= 31
}

const initialBillTo1 =
  getQueryString('bill_to_1') || getQueryString('bill_to1') || ''
const initialClientId =
  props.initialClientId ?? getQueryNumber('client_id') ?? null
const initialClientName =
  props.initialClientName || getQueryString('client_name') || getQueryString('client') || ''
const initialStartRaw =
  props.initialStart || getQueryString('start_date') || getQueryString('start') || ''
const initialDueRaw =
  props.initialDue || getQueryString('due_date') || getQueryString('due') || ''
const isInitialRangeValid = isValidDateRange(initialStartRaw, initialDueRaw)
if (initialStartRaw && initialDueRaw && !isInitialRangeValid) {
  ElMessage.error('Rentang tanggal (start date - end date) maksimal 31 hari')
}
const initialStart = isInitialRangeValid ? initialStartRaw : ''
const initialDue = isInitialRangeValid ? initialDueRaw : ''
const initialRate =
  getQueryNumber('exchange_rate') || getQueryNumber('rate') || 17717
const initialShipment =
  (getQueryString('shipment') || 'domestic').toLowerCase()
const initialViewMode =
  (getQueryString('view_mode') || getQueryString('view') || 'both') as 'both' | 'usd' | 'idr'

const viewMode = ref<'both' | 'usd' | 'idr'>(
  ['both', 'usd', 'idr'].includes(initialViewMode) ? initialViewMode : 'both'
)

const initialInvoiceStatus = getQueryString('invoice_status') || 'uninvoiced'
const initialCommodityRaw = getQueryString('commodity')
const initialCommodity = initialCommodityRaw
  ? initialCommodityRaw.split(',').map((s) => s.trim()).filter(Boolean)
  : []

const filter = ref<ProformaFilter>({
  client_id: initialClientId,
  client_name: initialClientName,
  bill_to_1: initialBillTo1,
  start_date: initialStart,
  due_date: initialDue,
  shipment: initialShipment,
  commodity: initialCommodity,
  exchange_rate: initialRate,
  invoice_status: initialInvoiceStatus,
})

const commodityOptions = ref<Commodity[]>([])
const commodityLoading = ref(false)
let commodityAbortController: AbortController | null = null

async function fetchCommodityOptions() {
  if (commodityAbortController) {
    commodityAbortController.abort()
  }
  commodityAbortController = new AbortController()
  const controller = commodityAbortController
  commodityLoading.value = true
  try {
    const res = await commodityService.list(undefined, controller.signal)
    if (res.status && Array.isArray(res.data)) {
      commodityOptions.value = res.data
    }
  } catch (err) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    console.error('Failed to load commodity options:', err)
  } finally {
    if (commodityAbortController === controller) {
      commodityLoading.value = false
    }
  }
}
fetchCommodityOptions()

const hasInvoicedComponents = computed(() => {
  return Boolean(
    proformaResult.value?.has_invoiced ||
    (proformaResult.value?.invoiced_count && proformaResult.value.invoiced_count > 0)
  )
})

function handleInvoiceStatusChange() {
  handleGenerate()
}

const billToOptions = ref<string[]>([])
const billToLoading = ref(false)
let billToAbortController: AbortController | null = null

const brinksCHRegex = /brink.*s\s+global\s+service.*-.*ch/i
const isBrinksCHSelected = computed(() => brinksCHRegex.test((filter.value.bill_to_1 || '').trim()))

async function fetchBillToOptions() {
  if (billToAbortController) {
    billToAbortController.abort()
  }
  billToAbortController = new AbortController()
  const controller = billToAbortController

  billToLoading.value = true
  try {
    const res = await proformaService.filterBillTo(
      filter.value.start_date || undefined,
      filter.value.due_date || undefined,
      controller.signal
    )
    if (res.status && Array.isArray(res.data)) {
      billToOptions.value = res.data
    } else {
      billToOptions.value = []
    }
  } catch (err) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    console.error('Failed to load bill_to1 options:', err)
  } finally {
    if (billToAbortController === controller) {
      billToLoading.value = false
    }
  }
}

function handleBillToChange(val: string | undefined) {
  selectedActivityIds.value = []
  selectedClient.value = null
  filter.value.client_id = null
  filter.value.client_name = ''
  if (val && brinksCHRegex.test(val.trim()) && clients.value.length === 0) {
    fetchClients(1, '')
  }
}

function handleBillToClear() {
  selectedActivityIds.value = []
  selectedClient.value = null
  filter.value.client_id = null
  filter.value.bill_to_1 = ''
  filter.value.client_name = ''
}

function handleBrinksClientSearch(query: string) {
  fetchClients(1, query)
}

function handleBrinksClientChange(clientId: number | null) {
  selectedActivityIds.value = []
  selectedClient.value = clientId ? (clients.value.find((c: Client | ClientReferenceItem) => c.client_id === clientId) || null) : null
}

function handleBrinksClientClear() {
  selectedActivityIds.value = []
  selectedClient.value = null
  filter.value.client_id = null
  fetchClients(1, '')
}

const dateRange = ref<[string, string] | null>(
  initialStart || initialDue ? [initialStart || '', initialDue || ''] : null
)

const pickedDate = ref<Date | null>(null)

const onCalendarChange = (dates: [Date, Date | null]) => {
  if (dates && dates[0] && !dates[1]) {
    pickedDate.value = dates[0]
  } else {
    pickedDate.value = null
  }
}

const onPickerVisibleChange = (visible: boolean) => {
  if (!visible) {
    pickedDate.value = null
  }
}

const disabledDate = (time: Date) => {
  if (!pickedDate.value) return false
  const pickedTime = new Date(pickedDate.value.getFullYear(), pickedDate.value.getMonth(), pickedDate.value.getDate()).getTime()
  const curTime = new Date(time.getFullYear(), time.getMonth(), time.getDate()).getTime()
  const diffDays = Math.abs(Math.round((curTime - pickedTime) / (1000 * 3600 * 24)))
  return diffDays > 31
}

const dateShortcuts = [
  {
    text: 'This Month',
    value: () => {
      const now = new Date()
      const start = new Date(now.getFullYear(), now.getMonth(), 1)
      const end = new Date(now.getFullYear(), now.getMonth() + 1, 0)
      return [start, end]
    },
  },
  {
    text: 'Last Month',
    value: () => {
      const now = new Date()
      const start = new Date(now.getFullYear(), now.getMonth() - 1, 1)
      const end = new Date(now.getFullYear(), now.getMonth(), 0)
      return [start, end]
    },
  },
  {
    text: 'Last 7 Days',
    value: () => {
      const end = new Date()
      const start = new Date()
      start.setTime(start.getTime() - 3600 * 1000 * 24 * 7)
      return [start, end]
    },
  },
  {
    text: 'Last 30 Days',
    value: () => {
      const end = new Date()
      const start = new Date()
      start.setTime(start.getTime() - 3600 * 1000 * 24 * 30)
      return [start, end]
    },
  },
]

const handleDateRangeChange = (val: [string, string] | null) => {
  pickedDate.value = null
  if (val && val.length === 2) {
    if (!isValidDateRange(val[0], val[1])) {
      ElMessage.error('Rentang tanggal (start date - end date) maksimal 31 hari')
      dateRange.value = null
      filter.value.start_date = ''
      filter.value.due_date = ''
      syncUrl()
      return
    }
    filter.value.start_date = val[0]
    filter.value.due_date = val[1]
  } else {
    filter.value.start_date = ''
    filter.value.due_date = ''
  }
  fetchBillToOptions()
  syncUrl()
}

const syncUrl = () => {
  syncQuery(
    {
      client_id: filter.value.client_id,
      client_name: filter.value.client_name,
      bill_to_1: filter.value.bill_to_1,
      start_date: filter.value.start_date,
      due_date: filter.value.due_date,
      shipment: filter.value.shipment,
      commodity: filter.value.commodity && filter.value.commodity.length > 0 ? filter.value.commodity.join(',') : undefined,
      exchange_rate: isClientKmkOrJisdor.value ? undefined : filter.value.exchange_rate,
      view_mode: viewMode.value,
      client: undefined,
      start: undefined,
      due: undefined,
      rate: undefined,
      view: undefined,
    },
    {
      shipment: 'domestic',
      exchange_rate: 17717,
      view_mode: 'both',
    }
  )
}

watch(viewMode, () => {
  if (proformaResult.value) {
    syncUrl()
  }
})

// Client selection & Invoice Generation permissions
const hasSelectedClient = computed(() => {
  return Boolean(filter.value.bill_to_1 || filter.value.client_id)
})

const canCreateInvoice = computed(() => {
  return Boolean(canWriteInvoice.value && hasSelectedClient.value)
})

watch(
  () => [filter.value.bill_to_1, filter.value.client_id],
  ([billTo, cId]) => {
    if (!billTo && !cId) {
      if (proformaResult.value) {
        proformaResult.value.client = undefined
      }
      selectedActivityIds.value = []
    }
  }
)

watch(canCreateInvoice, (allowed) => {
  if (!allowed) {
    selectedActivityIds.value = []
  }
})

function openGenerateInvoiceDialog() {
  if (!canCreateInvoice.value) {
    ElMessage.error('You do not have permission or a valid client to generate invoices')
    return
  }
  if (!proformaResult.value || selectedActivityIds.value.length === 0) {
    ElMessage.warning('Please select at least one activity')
    return
  }

  // Pre-fill period from due_date if not set
  if (!invoiceForm.period && proformaResult.value.due_date) {
    const parts = proformaResult.value.due_date.split('-')
    if (parts.length >= 2) {
      const monthNames = [
        'Januari', 'Februari', 'Maret', 'April', 'Mei', 'Juni',
        'Juli', 'Agustus', 'September', 'Oktober', 'November', 'Desember',
      ]
      const monthIndex = parseInt(parts[1], 10) - 1
      if (monthIndex >= 0 && monthIndex < 12) {
        invoiceForm.period = `${monthNames[monthIndex]} ${parts[0]}`
      }
    }
  }

  invoiceDialogVisible.value = true
}

async function submitGenerateInvoice() {
  if (!canCreateInvoice.value) {
    ElMessage.error('You do not have permission or a valid client to generate invoices')
    return
  }
  if (!invoiceForm.invoice_number.trim() || !invoiceForm.period.trim()) {
    ElMessage.warning('Please fill in Invoice Number and Period')
    return
  }
  if (selectedActivityIds.value.length === 0) {
    ElMessage.warning('No activities selected')
    return
  }

  invoiceSubmitting.value = true
  try {
    const effectiveBillTo = filter.value.bill_to_1 || undefined
    const effectiveClientId = filter.value.client_id || undefined
    let effectiveClientName: string | undefined

    if (selectedClient.value?.nama) {
      effectiveClientName = selectedClient.value.nama
    } else if (filter.value.client_id && filter.value.client_name) {
      effectiveClientName = filter.value.client_name
    }

    const req = {
      invoice_number: invoiceForm.invoice_number.trim(),
      period: invoiceForm.period.trim(),
      client_id: effectiveClientId,
      client_name: effectiveClientName,
      bill_to: effectiveBillTo,
      bill_to_1: effectiveBillTo,
      start_date: filter.value.start_date,
      due_date: filter.value.due_date,
      shipment: filter.value.shipment,
      exchange_rate: filter.value.exchange_rate,
      activity_ids: [...selectedActivityIds.value].filter((id) =>
        selectableRows.value.some((r) => r.activity_id === id)
      ),
    }

    const res = await invoiceService.generateFromProforma(req)
    if (res.status && res.data) {
      ElNotification({
        title: 'Invoice Created',
        message: `Invoice ${res.data.invoice_number} successfully frozen with ${res.data.details?.length || selectedActivityIds.value.length} activity details!`,
        type: 'success',
      })
      invoiceDialogVisible.value = false
      invoiceForm.invoice_number = ''
      router.push('/invoices')
    } else {
      ElMessage.error(res.message || 'Failed to generate invoice')
    }
  } catch (err: any) {
    const msg = err.response?.data?.message || err.message || 'Error generating invoice'
    ElMessage.error(msg)
  } finally {
    invoiceSubmitting.value = false
  }
}

// Client Kurs KMK / JISDOR check (auto exchange rate from table)
const isClientKmkOrJisdor = computed(() => {
  const clientObj =
    selectedClient.value ||
    clients.value.find((c: Client | ClientReferenceItem) => c.client_id === filter.value.client_id) ||
    proformaResult.value?.client
  const k = (clientObj?.kurs || proformaResult.value?.kurs_type || '')
    .toString()
    .toLowerCase()
    .trim()
  return k === 'kmk' || k === 'jisdor'
})

// Resolve active client shipment weight_type (falls back to domestic then first config)
function resolveActiveClientWeightType(): string | undefined {
  const activeClient = (proformaResult.value?.client || selectedClient.value) as Client | null | undefined
  const shipments = activeClient?.shipments
  if (!shipments || shipments.length === 0) return undefined
  const activeShipment = (proformaResult.value?.shipment || filter.value.shipment || 'domestic').toLowerCase()
  const match = shipments.find((s) => s.shipment === activeShipment)
    || shipments.find((s) => s.shipment === 'domestic')
    || shipments[0]
  return match?.weight_type
}

// Auto-detect VAT inclusion categorization
const weightHeaderLabel = computed(() => {
  if (resolveActiveClientWeightType() === 'troyounce') {
    return 'Weight (Tr.Oz)'
  }
  return 'Weight (Kg)'
})

const noVATCols = computed(() => {
  if (!proformaResult.value) return []
  return proformaResult.value.no_vat_columns || []
})

const vat11Cols = computed(() => {
  if (!proformaResult.value) return []
  return proformaResult.value.vat_1_1_columns || []
})

const vatStandardCols = computed(() => {
  if (!proformaResult.value) return []
  return proformaResult.value.vat_11_columns || []
})

const hasVAT1_1 = computed(() => vat11Cols.value.length > 0)
const hasVAT11 = computed(() => vatStandardCols.value.length > 0)
const hasAnyVAT = computed(() => hasVAT1_1.value || hasVAT11.value)

const isMixedVAT = computed(() => {
  let count = 0
  if (noVATCols.value.length > 0) count++
  if (vat11Cols.value.length > 0) count++
  if (vatStandardCols.value.length > 0) count++
  return count > 1
})

// Trip column helpers
function isTripCol(colName: string): boolean {
  if (!proformaResult.value) return false
  const found = proformaResult.value.charge_columns?.find((c) => c.charge_name === colName)
  return Boolean(found?.charge_matrix === 'per_trip' || (found?.sub_columns && found.sub_columns.length > 0))
}

const hasTripCol = computed(() => {
  if (!proformaResult.value) return false
  return (proformaResult.value.charge_columns || []).some(
    (c) => c.charge_matrix === 'per_trip' || (c.sub_columns && c.sub_columns.length > 0)
  )
})

function getVATColsColspan(cols: string[] | undefined): number {
  if (!cols) return 0
  let count = 0
  for (const c of cols) {
    count += isTripCol(c) ? 2 : 1
  }
  return count
}

function getChargeTripVal(chargeObj: any, subCol: 'Collect' | 'Delivery'): number {
  if (!chargeObj) return 0
  if (typeof chargeObj === 'object' && chargeObj !== null) {
    return Number(chargeObj[subCol]) || 0
  }
  return 0
}

function getScalarChargeVal(chargeObj: any): number {
  if (!chargeObj) return 0
  if (typeof chargeObj === 'number') return chargeObj
  if (typeof chargeObj === 'object' && chargeObj !== null) {
    return (Number(chargeObj.Collect) || 0) + (Number(chargeObj.Delivery) || 0)
  }
  return 0
}

const INSURANCE_REGEX = /(?:\b|_)(?:insurance|asuransi)(?:\b|_)/i

function isInsuranceCol(col: string): boolean {
  if (!col) return false
  return INSURANCE_REGEX.test(col)
}

function isBankNotes(row: ProformaActivityRow | any): boolean {
  if (!row) return false
  const cat = (row.category || row.commodity || '').toLowerCase().trim()
  if (cat.includes('bank note') || cat.includes('banknote') || cat.includes('valas')) return true
  if (!cat && typeof row.cur_amount === 'string' && row.cur_amount.trim().length > 0) return true
  return false
}

function shouldShowInsuranceBadge(row: ProformaActivityRow, col: string): boolean {
  if (!isInsuranceCol(col)) return false
  if (!isBankNotes(row)) return false
  if (!row.insurance_details || !Array.isArray(row.insurance_details) || row.insurance_details.length === 0) return false

  const chargeVal = getScalarChargeVal(row.charges?.[col])
  if (!chargeVal || chargeVal <= 0) return false

  return true
}

function shouldShowValasBadge(row: ProformaActivityRow): boolean {
  if (!row.cur_amount) return false
  if (!isBankNotes(row)) return false

  const isUsdMode = viewMode.value === 'usd' || proformaResult.value?.currency === 'USD'
  if (!isUsdMode) {
    return true
  }

  // When view_mode is USD, only display valas badge/details if insurance is involved
  const rowHasInsurance =
    (Array.isArray(row.insurance_details) && row.insurance_details.length > 0) ||
    Object.keys(row.charges || {}).some(
      (k) => isInsuranceCol(k) && Number(getScalarChargeVal(row.charges[k])) > 0
    )

  const proformaHasInsurance = [
    ...(proformaResult.value?.no_vat_columns || []),
    ...(proformaResult.value?.vat_1_1_columns || []),
    ...(proformaResult.value?.vat_11_columns || []),
    ...(proformaResult.value?.charge_columns?.map((c) => c.charge_name) || []),
  ].some((c) => isInsuranceCol(c))

  if (!rowHasInsurance && !proformaHasInsurance) {
    return false
  }

  return true
}

// Effective summary excluding unchecked selectable rows
const effectiveSummary = computed(() => {
  const res = proformaResult.value
  if (!res) {
    return {
      column_totals: {} as Record<string, any>,
      grand_total: 0,
      total_vat_1_1: 0,
      total_vat_11: 0,
      grand_total_idr: 0,
    }
  }
  const allRows = res.rows || []
  const includedRows = allRows.filter((r) => !isRowExcludedFromSummary(r))
  if (includedRows.length === allRows.length) {
    return res.summary
  }

  const colTotals: Record<string, any> = {}
  const dec = res.currency === 'USD' ? 2 : 0
  let grandTotal = 0

  for (const r of includedRows) {
    grandTotal = addRound(dec, grandTotal, Number(r.total) || 0)
    if (!r.charges) continue
    for (const [col, val] of Object.entries(r.charges)) {
      if (val && typeof val === 'object' && ('Collect' in val || 'Delivery' in val)) {
        const cur = (colTotals[col] && typeof colTotals[col] === 'object')
          ? colTotals[col]
          : { Collect: 0, Delivery: 0 }
        colTotals[col] = {
          Collect: addRound(dec, cur.Collect || 0, Number(val.Collect) || 0),
          Delivery: addRound(dec, cur.Delivery || 0, Number(val.Delivery) || 0),
        }
      } else {
        colTotals[col] = addRound(dec, Number(colTotals[col]) || 0, getScalarChargeVal(val))
      }
    }
  }

  const sumColGroup = (cols: string[]) =>
    cols.reduce((acc, col) => {
      const val = colTotals[col]
      if (val && typeof val === 'object' && ('Collect' in val || 'Delivery' in val)) {
        return addRound(dec, acc, Number(val.Collect) || 0, Number(val.Delivery) || 0)
      }
      return addRound(dec, acc, getScalarChargeVal(val))
    }, 0)

  const totalVat1_1 = sumColGroup(vat11Cols.value)
  const totalVat11 = sumColGroup(vatStandardCols.value)
  const rate = res.exchange_rate || res.currency_rate || 0
  const grandTotalIDR = res.currency === 'IDR' ? grandTotal : mulRound(grandTotal, rate, 0)

  return {
    ...res.summary,
    column_totals: colTotals,
    grand_total: grandTotal,
    total_vat_1_1: totalVat1_1,
    total_vat_11: totalVat11,
    grand_total_idr: grandTotalIDR,
  }
})

// Per-column VAT 1.1% and Total helpers for active currency
function getColVat1_1(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = effectiveSummary.value.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  if (proformaResult.value.currency === 'USD') {
    return Math.round(colVal * 0.011 * 100) / 100
  }
  return Math.ceil(colVal * 0.011)
}

function getColTotal1_1(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = effectiveSummary.value.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  const vat = getColVat1_1(col, subCol)
  if (proformaResult.value.currency === 'USD') {
    return Math.round((colVal + vat) * 100) / 100
  }
  return colVal + vat
}

// Per-column VAT 11% and Total helpers for active currency
function getColVat11(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = effectiveSummary.value.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  if (proformaResult.value.currency === 'USD') {
    return Math.round(colVal * 0.11 * 100) / 100
  }
  return Math.ceil(colVal * 0.11)
}

function getColTotal11(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = effectiveSummary.value.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  const vat = getColVat11(col, subCol)
  if (proformaResult.value.currency === 'USD') {
    return Math.round((colVal + vat) * 100) / 100
  }
  return colVal + vat
}

// Subtotal, VAT 1.1%, VAT 11%, and Total calculations for active currency
const subtotal = computed(() => {
  if (!proformaResult.value) return 0
  return effectiveSummary.value.grand_total
})

const vat1_1Amount = computed(() => {
  if (!proformaResult.value || !hasVAT1_1.value) return 0
  const base1_1 = effectiveSummary.value.total_vat_1_1 ?? 0
  if (proformaResult.value.currency === 'USD') {
    return mulRound(base1_1, 0.011, 2)
  }
  return mulCeil(base1_1, 0.011, 0)
})

const vat11Amount = computed(() => {
  if (!proformaResult.value || !hasVAT11.value) return 0
  const base11 = effectiveSummary.value.total_vat_11 ?? 0
  if (proformaResult.value.currency === 'USD') {
    return mulRound(base11, 0.11, 2)
  }
  return mulCeil(base11, 0.11, 0)
})

const finalTotal = computed(() => {
  if (!proformaResult.value) return 0
  if (hasAnyVAT.value) {
    if (proformaResult.value.currency === 'USD') {
      return addRound(2, subtotal.value, vat1_1Amount.value, vat11Amount.value)
    }
    return addRound(0, subtotal.value, vat1_1Amount.value, vat11Amount.value)
  }
  return subtotal.value
})

// Converted IDR helpers (for dual footer when currency === 'USD')
function getColSubtotalIDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rate = proformaResult.value.exchange_rate || proformaResult.value.currency_rate || 0
  const rawVal = effectiveSummary.value.column_totals?.[col]
  let colVal = 0
  if (subCol) {
    colVal = getChargeTripVal(rawVal, subCol)
  } else {
    colVal = getScalarChargeVal(rawVal)
  }
  return Math.round(colVal * rate)
}

function getColVat1_1IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const subIDR = getColSubtotalIDR(col, subCol)
  return Math.ceil(subIDR * 0.011)
}

function getColTotal1_1IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  return getColSubtotalIDR(col, subCol) + getColVat1_1IDR(col, subCol)
}

function getColVat11IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const subIDR = getColSubtotalIDR(col, subCol)
  return Math.ceil(subIDR * 0.11)
}

function getColTotal11IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  return getColSubtotalIDR(col, subCol) + getColVat11IDR(col, subCol)
}

const subtotalIDR = computed(() => {
  if (!proformaResult.value) return 0
  if (effectiveSummary.value.grand_total_idr !== undefined) {
    return effectiveSummary.value.grand_total_idr
  }
  const rate = proformaResult.value.exchange_rate || proformaResult.value.currency_rate || 0
  return mulRound(subtotal.value, rate, 0)
})

const vat1_1InIDR = computed(() => {
  if (!proformaResult.value || !hasVAT1_1.value) return 0
  const rate = proformaResult.value.exchange_rate || proformaResult.value.currency_rate || 0
  const sub1_1IDR = mulRound(effectiveSummary.value.total_vat_1_1 ?? 0, rate, 0)
  return mulCeil(sub1_1IDR, 0.011, 0)
})

const vat11InIDR = computed(() => {
  if (!proformaResult.value || !hasVAT11.value) return 0
  const rate = proformaResult.value.exchange_rate || proformaResult.value.currency_rate || 0
  const sub11IDR = mulRound(effectiveSummary.value.total_vat_11 ?? 0, rate, 0)
  return mulCeil(sub11IDR, 0.11, 0)
})

const finalTotalIDR = computed(() => {
  if (!proformaResult.value) return 0
  if (hasAnyVAT.value) {
    return addRound(0, subtotalIDR.value, vat1_1InIDR.value, vat11InIDR.value)
  }
  return subtotalIDR.value
})

let currentAbortController: AbortController | null = null
let clientLookupAbortController: AbortController | null = null

async function fetchClients(page = 1, search = '') {
  if (clientLookupAbortController) {
    clientLookupAbortController.abort()
  }
  clientLookupAbortController = new AbortController()
  const controller = clientLookupAbortController

  clientLoading.value = true
  try {
    const res = await clientService.listReference({ nama: search, page, limit: 10 }, controller.signal)
    if (res.data) {
      let items: (Client | ClientReferenceItem)[] = res.data
      clientPage.value = res.pagination?.page ?? page
      clientTotal.value = res.pagination?.total ?? items.length
      clientSearch.value = search
      if (selectedClient.value && !items.some((c) => c.client_id === selectedClient.value?.client_id)) {
        items = [selectedClient.value, ...items]
      }
      clients.value = items
    }
  } catch (err) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    console.error('Failed to load client options:', err)
  } finally {
    if (clientLookupAbortController === controller) {
      clientLoading.value = false
    }
  }
}

function prevClientPage() {
  if (clientPage.value > 1) {
    fetchClients(clientPage.value - 1, clientSearch.value)
  }
}

function nextClientPage() {
  if (clientPage.value < totalClientPages.value) {
    fetchClients(clientPage.value + 1, clientSearch.value)
  }
}

async function handleGenerate() {
  if (!filter.value.start_date || !filter.value.due_date) {
    ElMessage.warning('Please select Due Date Range')
    return
  }
  if (!isValidDateRange(filter.value.start_date, filter.value.due_date)) {
    ElMessage.error('Rentang tanggal (start date - end date) maksimal 31 hari')
    return
  }
  /* if (!filter.value.client_id && !filter.value.client_name) {
    ElMessage.warning('Please select a Client')
    return
  } */

  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController

  loading.value = true
  try {
    const payload = {
      ...filter.value,
      view_mode: viewMode.value,
    }
    const res = await proformaService.generate(payload, controller.signal, {
      priority: 'high'
    })
    if (res.status && res.data) {
      // Precompute OR numbers array to avoid regex parsing during template render
      if (res.data.rows) {
        for (let i = 0; i < res.data.rows.length; i++) {
          const r = res.data.rows[i]
          r._orNumbers = parseOrNumbers(r.or_number)
        }
      }
      tablePage.value = 1
      proformaResult.value = res.data
      if (res.data.exchange_rate) {
        filter.value.exchange_rate = res.data.exchange_rate
      }
      selectedActivityIds.value = canCreateInvoice.value
        ? res.data.rows.filter(isRowSelectable).map((r) => r.activity_id)
        : []

      // Switch viewMode based on active currency
      if (res.data.currency === 'IDR') {
        viewMode.value = 'idr'
      } else {
        viewMode.value = 'usd'
      }

      ElMessage.success(`Proforma generated with ${res.data.rows.length} activity rows`)
      syncUrl()
    } else {
      ElMessage.error(res.message || 'Failed to generate proforma invoice')
    }
  } catch (err: any) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    const msg = err.response?.data?.message || err.message || 'Error generating proforma'
    ElMessage.error(msg)
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

function resetFilter() {
  filter.value = {
    client_id: null,
    client_name: '',
    bill_to_1: '',
    start_date: '',
    due_date: '',
    shipment: 'domestic',
    commodity: [],
    exchange_rate: 17717,
    invoice_status: 'uninvoiced',
  }
  proformaResult.value = null
  tablePage.value = 1
  selectedActivityIds.value = []
  invoiceForm.invoice_number = ''
  invoiceForm.period = ''
  viewMode.value = 'both'
  dateRange.value = null
  fetchBillToOptions()
  syncUrl()
}

function formatDate(d: string | null | undefined): string {
  if (!d) return '-'
  return d.substring(0, 10)
}

function formatNumber(num: number | null | undefined, decimals = 0): string {
  if (num === null || num === undefined || isNaN(num)) return '0'
  return num.toLocaleString('id-ID', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  })
}

function formatWeight(num: number | null | undefined): string {
  if (num === null || num === undefined || isNaN(num)) return '0'
  const isTroy = resolveActiveClientWeightType() === 'troyounce'
  const dec = isTroy ? 2 : 3
  return num.toLocaleString('id-ID', {
    minimumFractionDigits: dec,
    maximumFractionDigits: dec,
  })
}

function formatCellCharge(val: number | undefined, currency: string = 'USD'): string {
  if (val === undefined || val === null || val === 0) return '-'
  return formatNumber(val, currency === 'USD' ? 2 : 0)
}

function formatInsuranceRate(rate: number | null | undefined): string {
  if (rate === null || rate === undefined || isNaN(rate)) return '0'
  return rate.toLocaleString('id-ID', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 4,
  })
}

function parseOrNumbers(raw?: string): string[] {
  if (!raw) return []
  return raw
    .split(/[,;\n]+/)
    .map(s => s.trim())
    .filter(Boolean)
}

function copyToClipboard(text: string) {
  if (navigator?.clipboard?.writeText) {
    navigator.clipboard.writeText(text).then(() => {
      ElMessage.success('Copied to clipboard')
    }).catch(() => {
      ElMessage.info(text)
    })
  } else {
    ElMessage.info(text)
  }
}

const downloadingExcel = ref(false)

async function exportToExcel() {
  if (!proformaResult.value) return
  if (!isValidDateRange(filter.value.start_date, filter.value.due_date)) {
    ElMessage.error('Rentang tanggal (start date - end date) maksimal 31 hari')
    return
  }

  downloadingExcel.value = true
  try {
    const payload = {
      ...filter.value,
      view_mode: viewMode.value,
    }
    if (proformaResult.value?.exchange_rate) {
      payload.exchange_rate = proformaResult.value.exchange_rate
    }
    const blob = await proformaService.downloadReport(payload)
    const res = proformaResult.value
    const clientName = (res.client_name || 'report').replace(/[^a-zA-Z0-9_-]/g, '_')
    const fileName = `Proforma_Invoice_${clientName}_${res.start_date}_to_${res.due_date}.xlsx`

    const url = window.URL.createObjectURL(new Blob([blob], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }))
    const link = document.createElement('a')
    link.href = url
    link.download = fileName
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    window.URL.revokeObjectURL(url)

    ElMessage.success('Excel report downloaded successfully')
  } catch (err: any) {
    ElMessage.error(err?.response?.data?.message || err?.message || 'Failed to download Excel report')
  } finally {
    downloadingExcel.value = false
  }
}


watch(
  () => [
    route.query.client_id,
    route.query.client_name,
    route.query.client,
    route.query.start_date,
    route.query.start,
    route.query.due_date,
    route.query.due,
    route.query.exchange_rate,
    route.query.view_mode,
  ],
  async () => {
    const cId = getQueryNumber('client_id') ?? null
    const cName = getQueryString('client_name') || getQueryString('client') || ''
    const sDate = getQueryString('start_date') || getQueryString('start') || ''
    const dDate = getQueryString('due_date') || getQueryString('due') || ''
    const rate = getQueryNumber('exchange_rate') || 17717
    const vm = (getQueryString('view_mode') || 'both') as 'both' | 'usd' | 'idr'

    if (
      filter.value.client_id !== cId ||
      filter.value.start_date !== sDate ||
      filter.value.due_date !== dDate ||
      filter.value.exchange_rate !== rate ||
      viewMode.value !== vm
    ) {
      filter.value.client_id = cId
      filter.value.client_name = cName
      filter.value.exchange_rate = rate
      viewMode.value = vm

      if (sDate && dDate && !isValidDateRange(sDate, dDate)) {
        ElMessage.error('Rentang tanggal (start date - end date) maksimal 31 hari')
        filter.value.start_date = ''
        filter.value.due_date = ''
        dateRange.value = null
      } else {
        filter.value.start_date = sDate
        filter.value.due_date = dDate
        dateRange.value = sDate || dDate ? [sDate, dDate] : null
      }

      if ((cId || cName) && filter.value.start_date && filter.value.due_date) {
        await handleGenerate()
      }
    }
  }
)

onMounted(async () => {
  await Promise.all([fetchBillToOptions(), fetchClients(1, '')])
  if (filter.value.client_id && !selectedClient.value) {
    const found = clients.value.find((c: Client | ClientReferenceItem) => c.client_id === filter.value.client_id)
    if (found) {
      selectedClient.value = found
      filter.value.client_name = found.nama
    } else {
      try {
        const cRes = await clientService.listReference({ client_id: filter.value.client_id })
        const clientData = cRes.data?.[0]
        if (clientData) {
          selectedClient.value = clientData
          filter.value.client_name = clientData.nama
          if (!clients.value.some((c: Client | ClientReferenceItem) => c.client_id === clientData.client_id)) {
            clients.value = [clientData, ...clients.value]
          }
        }
      } catch {
        // ignore
      }
    }
  }
  // Auto-generate if props or URL query were passed
  if ((filter.value.bill_to_1 || filter.value.client_id || filter.value.client_name) && filter.value.start_date && filter.value.due_date) {
    if (isValidDateRange(filter.value.start_date, filter.value.due_date)) {
      await handleGenerate()
    } else {
      ElMessage.error('Rentang tanggal (start date - end date) maksimal 31 hari')
      filter.value.start_date = ''
      filter.value.due_date = ''
      dateRange.value = null
    }
  }
})

onUnmounted(() => {
  if (currentAbortController) currentAbortController.abort()
  if (clientLookupAbortController) clientLookupAbortController.abort()
})
</script>

<style scoped>
.proforma-management {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.glass-panel {
  background: var(--el-bg-color-overlay, #ffffff);
  border-radius: 12px;
  border: 1px solid var(--el-border-color-light, #e2e8f0);
  padding: 20px;
  box-shadow: 0 4px 20px -2px rgba(0, 0, 0, 0.05);
}

.panel-title {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 20px;
}

.title-icon {
  font-size: 28px;
  color: var(--el-color-primary, #409eff);
}

.panel-title h3 {
  margin: 0;
  font-size: 1.15rem;
  font-weight: 700;
  color: var(--el-text-color-primary, #1e293b);
}

.panel-title .subtitle {
  margin: 2px 0 0;
  font-size: 0.85rem;
  color: var(--el-text-color-secondary, #64748b);
}

.filter-grid {
  display: grid;
  grid-template-columns: minmax(180px, 1.2fr) minmax(260px, 1.5fr) minmax(130px, 0.8fr) minmax(160px, 0.9fr) auto;
  gap: 16px;
  align-items: flex-end;
}

.filter-grid-with-client {
  grid-template-columns: minmax(160px, 1.1fr) minmax(160px, 1.1fr) minmax(220px, 1.4fr) minmax(120px, 0.8fr) minmax(140px, 0.9fr) auto;
}

.filter-item {
  min-width: 0;
}

.filter-item-daterange {
  min-width: 0;
}

.filter-item-daterange :deep(.el-date-editor) {
  width: 100% !important;
  max-width: 100% !important;
  min-width: 0 !important;
  box-sizing: border-box;
}

@media (max-width: 1520px) {
  .filter-grid-with-client {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

.filter-label {
  display: block;
  font-size: 0.8rem;
  font-weight: 600;
  margin-bottom: 6px;
  color: var(--el-text-color-regular, #475569);
}

.required {
  color: #ef4444;
}

.client-option {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
}

.filter-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}

.generate-btn {
  background: linear-gradient(135deg, #3b82f6 0%, #1d4ed8 100%);
  border: none;
  font-weight: 600;
}

/* Meta Toolbar */
.meta-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 16px;
  padding: 14px 20px;
}

.meta-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 16px;
}

.meta-item {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 0.88rem;
}

.meta-label {
  color: var(--el-text-color-secondary, #64748b);
}

.meta-val {
  color: var(--el-text-color-primary, #0f172a);
}

.toolbar-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

/* Table Banners */
.table-banner {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 18px;
  border-radius: 8px 8px 0 0;
  font-weight: 700;
  font-size: 0.95rem;
}

.usd-banner {
  background: linear-gradient(90deg, #fef08a 0%, #fef9c3 100%);
  color: #854d0e;
  border-bottom: 2px solid #eab308;
}

.idr-banner {
  background: linear-gradient(90deg, #e0f2fe 0%, #f0f9ff 100%);
  color: #0369a1;
  border-bottom: 2px solid #0284c7;
}

.table-banner .banner-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.horizontal-scroll-wrapper {
  overflow-x: auto;
  border: 1px solid var(--el-border-color-light, #e2e8f0);
  border-top: none;
  border-radius: 0 0 8px 8px;
}

/* Matrix Table Styling matching Screenshot */
.proforma-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.82rem;
  white-space: nowrap;
}

.proforma-table th,
.proforma-table td {
  padding: 8px 12px;
  border: 1px solid #cbd5e1;
}

/* Super Headers */
.super-header-row th {
  font-size: 0.85rem;
  font-weight: 800;
  letter-spacing: 0.5px;
  text-align: center;
}

.th-activity-group {
  background-color: #f1f5f9;
  color: #334155;
}

/* Light Blue Non-VAT Header */
.vat-novat {
  background-color: #e0f2fe !important;
  color: #0369a1 !important;
  font-weight: 900;
  border-color: #7dd3fc !important;
}

.vat-novat-cell {
  background-color: #e0f2fe !important;
  color: #0369a1 !important;
  font-weight: 700;
  text-align: center;
}

.vat-novat-bg {
  background-color: #f0f9ff;
  color: #0c4a6e !important;
  font-weight: 700;
}

/* Yellow VAT 1.1% Header matching Screenshot */
.vat-11 {
  background-color: #ffff00 !important;
  color: #000000 !important;
  font-weight: 900;
  border-color: #ca8a04 !important;
}

.vat-11-cell {
  background-color: #ffff00 !important;
  color: #000000 !important;
  font-weight: 700;
  text-align: center;
}

.vat-11-bg {
  background-color: #fffde7;
  color: #854d0e !important;
  font-weight: 700;
}

/* Grey VAT 11% Header matching Screenshot */
.vat-standard {
  background-color: #d1d5db !important;
  color: #111827 !important;
  font-weight: 900;
  border-color: #9ca3af !important;
}

.vat-standard-cell {
  background-color: #e5e7eb !important;
  color: #111827 !important;
  font-weight: 700;
  text-align: center;
}

.vat-standard-bg {
  background-color: #f3f4f6;
  color: #1e293b !important;
  font-weight: 700;
}

.th-total-group,
.col-row-total {
  background-color: #e2e8f0;
  color: #0f172a;
  font-weight: 800;
  text-align: center;
}

.sub-header-row th {
  background-color: #f8fafc;
  color: #1e293b;
  font-weight: 700;
}

.sub-header-subrow th {
  background-color: #f1f5f9;
  color: #334155;
  font-size: 0.78rem;
  font-weight: 700;
  text-align: center;
  padding: 4px 8px;
}

.sub-col-header {
  font-size: 0.78rem;
  font-weight: 700;
  text-align: center;
  padding: 4px 8px;
}

.route-badge {
  display: inline-block;
  background: #f1f5f9;
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 0.78rem;
  color: #334155;
}

.data-row:hover {
  background-color: rgba(59, 130, 246, 0.05);
}

.row-total-cell {
  background-color: #f8fafc;
  color: #0f172a;
}

/* Footers and Totals matching Screenshot */
.summary-row td {
  background-color: #ffffff;
  border-top: 2px solid #000000;
  border-bottom: 2px solid #000000;
  font-weight: 800;
}

.summary-row.summary-has-vat td {
  border-bottom: 1px solid #cbd5e1;
}

.grand-total-cell {
  background-color: #fef08a !important;
  color: #854d0e !important;
  font-weight: 900;
  font-size: 0.92rem;
}

.calc-footer-row td {
  padding: 8px 12px;
  background-color: #ffffff;
  border-bottom: 1px solid #e2e8f0;
  font-size: 0.88rem;
}

.subtotal-row td {
  border-top: 1px solid #cbd5e1;
  color: #1e293b;
}

.vat-row td {
  color: #b45309;
}

.total-row td {
  background-color: #f8fafc;
  border-top: 2px solid #000000;
  border-bottom: 3px double #000000;
  font-size: 0.95rem;
  font-weight: 800;
}

.total-row td:last-child {
  background-color: #fef08a !important;
  color: #854d0e !important;
  font-size: 1rem;
}

.idr-panel {
  margin-top: 24px;
}

.empty-guide-panel {
  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 280px;
}

.empty-icon-wrapper {
  color: var(--el-color-primary, #409eff);
  opacity: 0.7;
}

.text-right {
  text-align: right;
}

.text-center {
  text-align: center;
}

.font-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}

.font-bold {
  font-weight: 700;
}

.text-secondary {
  color: var(--el-text-color-secondary, #64748b);
}

/* Dark Mode Table Theme Overrides */
html.dark .proforma-table th,
html.dark .proforma-table td {
  border-color: rgba(255, 255, 255, 0.12);
}

html.dark .th-activity-group {
  background-color: rgba(255, 255, 255, 0.06);
  color: #e2e8f0;
}

html.dark .sub-header-row th {
  background-color: rgba(255, 255, 255, 0.04);
  color: #cbd5e1;
}

html.dark .vat-novat {
  background-color: #0369a1 !important;
  color: #f0f9ff !important;
  border-color: #0284c7 !important;
}

html.dark .vat-novat-cell {
  background-color: #075985 !important;
  color: #f0f9ff !important;
}

html.dark .vat-novat-bg {
  background-color: rgba(14, 165, 233, 0.16) !important;
  color: #bae6fd !important;
  font-weight: 700;
}

html.dark .vat-11 {
  background-color: #eab308 !important;
  color: #000000 !important;
  border-color: #ca8a04 !important;
}

html.dark .vat-11-cell {
  background-color: #ca8a04 !important;
  color: #ffffff !important;
}

html.dark .vat-11-bg {
  background-color: rgba(234, 179, 8, 0.18) !important;
  color: #fde047 !important;
  font-weight: 700;
}

html.dark .vat-standard {
  background-color: #475569 !important;
  color: #f8fafc !important;
  border-color: #64748b !important;
}

html.dark .vat-standard-cell {
  background-color: #334155 !important;
  color: #f8fafc !important;
}

html.dark .vat-standard-bg {
  background-color: rgba(148, 163, 184, 0.16) !important;
  color: #f1f5f9 !important;
  font-weight: 700;
}

html.dark .th-total-group,
html.dark .col-row-total {
  background-color: rgba(255, 255, 255, 0.08);
  color: #f8fafc;
}

html.dark .row-total-cell {
  background-color: rgba(255, 255, 255, 0.04);
  color: #f8fafc;
}

html.dark .summary-row td {
  background-color: rgba(15, 23, 42, 0.95);
  color: #f8fafc;
  border-top: 2px solid rgba(255, 255, 255, 0.3);
  border-bottom: 2px solid rgba(255, 255, 255, 0.3);
}

html.dark .summary-row.summary-has-vat td {
  border-bottom: 1px solid rgba(255, 255, 255, 0.15);
}

html.dark .calc-footer-row td {
  background-color: rgba(15, 23, 42, 0.85);
  color: #cbd5e1;
  border-color: rgba(255, 255, 255, 0.12);
}

html.dark .subtotal-row td {
  border-top: 1px solid rgba(255, 255, 255, 0.2);
}

html.dark .vat-row td {
  color: #f59e0b;
}

html.dark .total-row td {
  background-color: rgba(15, 23, 42, 0.95);
  border-top: 2px solid rgba(255, 255, 255, 0.4);
  border-bottom: 3px double rgba(255, 255, 255, 0.4);
  color: #f8fafc;
}

html.dark .total-row td:last-child {
  background-color: rgba(234, 179, 8, 0.25) !important;
  color: #fde047 !important;
}

html.dark .route-badge {
  background: rgba(255, 255, 255, 0.08);
  color: #e2e8f0;
}

@media (max-width: 1024px) {
  .filter-grid {
    grid-template-columns: 1fr 1fr;
    gap: 14px;
    align-items: flex-start;
  }

  .filter-item-daterange {
    grid-column: 1 / -1;
    min-width: 100%;
  }

  .filter-actions {
    grid-column: 1 / -1;
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: flex-start;
    flex-wrap: wrap;
    gap: 10px;
    margin-top: 4px;
    padding-top: 14px;
    border-top: 1px dashed var(--border-color, #e2e8f0);
    width: 100%;
  }

  .filter-actions .el-button+.el-button {
    margin-left: 0 !important;
  }

  .generate-btn {
    min-width: 180px;
  }

  .meta-toolbar {
    flex-direction: column;
    align-items: stretch;
    gap: 14px;
  }

  .meta-chips {
    width: 100%;
    gap: 10px;
  }

  .toolbar-actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: flex-start;
    gap: 10px;
    width: 100%;
  }

  .toolbar-actions .el-button+.el-button {
    margin-left: 0 !important;
  }
}

@media (max-width: 640px) {
  .filter-grid {
    grid-template-columns: 1fr;
  }

  .filter-actions {
    flex-direction: column;
  }

  .filter-actions .el-button {
    width: 100%;
    margin-left: 0 !important;
  }

  .toolbar-actions {
    flex-direction: column;
    align-items: stretch;
  }

  .toolbar-actions .el-radio-group {
    width: 100%;
    display: flex;
  }

  .toolbar-actions .el-radio-button {
    flex: 1;
  }

  .toolbar-actions .el-radio-button__inner {
    width: 100%;
  }

  .toolbar-actions .el-button {
    width: 100%;
    margin-left: 0 !important;
  }
}

.select-pagination {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 6px 12px;
  border-top: 1px solid var(--el-border-color-lighter, #ebeef5);
  font-size: 12px;
  color: var(--el-text-color-secondary, #909399);
}

.pagination-info {
  font-weight: 500;
  user-select: none;
}

.or-more-link {
  font-size: 11px !important;
  margin-left: 6px;
  font-family: inherit;
  vertical-align: baseline;
  font-weight: 600;
  cursor: pointer;
}

.or-tag {
  background-color: #f1f5f9;
  color: #334155;
  border: 1px solid #cbd5e1;
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 11px;
}

html.dark .or-tag {
  background-color: #1e293b !important;
  color: #cbd5e1 !important;
  border-color: #334155 !important;
}

html.dark .or-popover-header {
  border-bottom-color: #334155 !important;
}

html.dark .or-popover-title {
  color: #f1f5f9 !important;
}

/* Pagination Footer */
.pagination-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  background: rgba(255, 255, 255, 0.6);
  backdrop-filter: blur(8px);
  border-top: 1px solid var(--el-border-color-lighter, #ebeef5);
  flex-wrap: wrap;
  gap: 12px;
}

.pagination-summary {
  font-size: 13px;
  color: var(--el-text-color-secondary, #64748b);
}

html.dark .pagination-footer {
  background: rgba(30, 41, 59, 0.7);
  border-top-color: #334155;
}

/* Modal Singleton Styles */
.or-modal-body {
  padding: 8px 0;
}

.or-modal-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
}

.or-tags-scroll {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-height: 280px;
  overflow-y: auto;
  padding: 8px;
  border: 1px solid var(--el-border-color-lighter, #e2e8f0);
  border-radius: 6px;
  background: #f8fafc;
}

html.dark .or-tags-scroll {
  background: #0f172a;
  border-color: #334155;
}

.insurance-modal-body {
  padding: 8px 0;
}

.insurance-modal-subtitle {
  font-size: 13px;
  color: var(--el-text-color-secondary, #64748b);
  margin-bottom: 12px;
}

.insurance-modal-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.insurance-modal-table th,
.insurance-modal-table td {
  padding: 8px 12px;
  border: 1px solid var(--el-border-color-lighter, #e2e8f0);
}

.insurance-modal-table th {
  background: #f1f5f9;
  font-weight: 600;
}

html.dark .insurance-modal-table th {
  background: #1e293b;
  border-color: #334155;
}

html.dark .insurance-modal-table td {
  border-color: #334155;
}

.insurance-cell-wrapper {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  justify-content: flex-end;
  width: 100%;
}

.insurance-badge {
  cursor: pointer;
  font-size: 10px;
  padding: 0 4px;
  height: 18px;
  line-height: 16px;
}

.data-row.is-invoiced-row {
  background-color: rgba(16, 185, 129, 0.05);
}

.data-row.is-unchecked-excluded {
  opacity: 0.52;
}

.data-row.is-unchecked-excluded td:not(:first-child) {
  text-decoration: line-through;
}

.invoiced-col-cell {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 3px;
}

.invoiced-icon {
  font-size: 15px;
  color: #10b981;
}

.invoiced-tag {
  margin-left: 6px;
  font-size: 10px;
  padding: 0 4px;
  height: 20px;
  line-height: 18px;
  vertical-align: middle;
}

.or-more-btn {
  font-size: 10px;
  font-weight: 600;
  cursor: pointer;
  font-family: inherit;
}

.valas-badge {
  font-size: 11px;
}

.route-expired-badge {
  border: 1px dashed var(--el-color-danger, #f56c6c) !important;
  color: var(--el-color-danger, #f56c6c) !important;
  opacity: 0.9;
}

.expired-route-notice {
  display: block;
  margin-top: 2px;
}

/* Display All instead of -1 for Proforma page sizes */
:deep(.is-all-selected .el-select__selected-item span),
:deep(.is-all-selected .el-select__placeholder span) {
  font-size: 0;
}

:deep(.is-all-selected .el-select__selected-item span::after),
:deep(.is-all-selected .el-select__placeholder span::after) {
  content: 'All';
  font-size: 12px;
}
</style>

<style>
.proforma-sizes-popper .el-select-dropdown__item:last-child span {
  font-size: 0;
}

.proforma-sizes-popper .el-select-dropdown__item:last-child span::after {
  content: 'All';
  font-size: 13px;
}
</style>
