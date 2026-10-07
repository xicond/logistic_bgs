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

      <div class="filter-grid">
        <div class="filter-item">
          <label class="filter-label">Client Name <span class="required">*</span></label>
          <el-select v-model="filter.client_id" placeholder="Select client..." clearable filterable remote
            :remote-method="handleClientSearch" :loading="clientLoading" tabindex="1" class="full-width"
            @change="handleClientChange" @clear="handleClientClear">
            <el-option v-for="c in clients" :key="c.client_id" :label="c.nama" :value="c.client_id">
              <div class="client-option">
                <span>{{ c.nama }}</span>
                <el-tag size="small" type="info" effect="plain">{{ c.kurs.toUpperCase() }}</el-tag>
              </div>
            </el-option>
            <template #footer>
              <div class="select-pagination">
                <el-button size="small" text :disabled="clientPage <= 1 || clientLoading" @click.stop="prevClientPage">
                  <el-icon>
                    <ArrowLeft />
                  </el-icon>
                </el-button>
                <span class="pagination-info">
                  Page {{ clientPage }} / {{ totalClientPages }} ({{ clientTotal }})
                </span>
                <el-button size="small" text :disabled="clientPage >= totalClientPages || clientLoading"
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
            range-separator="to" start-placeholder="Start due date" end-placeholder="End due date" value-format="YYYY-MM-DD"
            format="YYYY-MM-DD" :shortcuts="isMobile ? [] : dateShortcuts" style="width: 100%" tabindex="2"
            @change="handleDateRangeChange" />
        </div>

        <div class="filter-item">
          <label class="filter-label">Exchange Rate (USD to IDR)</label>
          <el-input-number v-model="filter.exchange_rate" :min="1" :step="50" :precision="0" controls-position="right"
            style="width: 100%" tabindex="4" />
        </div>

        <div class="filter-actions">
          <el-button type="primary" :loading="loading" class="generate-btn" tabindex="5" @click="handleGenerate">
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
          </el-tag>
        </div>
      </div>

      <div class="toolbar-actions">
        <el-radio-group v-model="viewMode" size="small">
          <el-radio-button value="both" :disabled="proformaResult?.summary?.grand_total_usd === 0">Both (USD &
            IDR)</el-radio-button>
          <el-radio-button value="usd" :disabled="proformaResult?.summary?.grand_total_usd === 0">USD
            Only</el-radio-button>
          <el-radio-button value="idr">IDR Only</el-radio-button>
        </el-radio-group>

        <el-button type="success" plain size="small" @click="exportToExcel">
          <el-icon>
            <Download />
          </el-icon>
          Export CSV / Excel
        </el-button>
      </div>
    </div>

    <!-- Warnings Alert Banner (e.g. Missing Exchange Rates) -->
    <el-alert v-if="proformaResult && proformaResult.warnings && proformaResult.warnings.length > 0" type="warning"
      show-icon :closable="true" class="glass-panel proforma-warning-alert" style="margin-bottom: 20px;">
      <template #title>
        <span class="font-bold">Exchange Rate Notice ({{ proformaResult.warnings.length }} warning{{
          proformaResult.warnings.length > 1 ? 's' : '' }})</span>
      </template>
      <ul style="margin: 6px 0 0 18px; padding: 0; font-size: 13px; line-height: 1.6;">
        <li v-for="(w, wIdx) in proformaResult.warnings" :key="wIdx">{{ w }}</li>
      </ul>
    </el-alert>

    <!-- Table 1: USD Breakdown (Yellow: 1.1% Exclude, Grey: 11% Exclude) -->
    <div
      v-if="proformaResult && (viewMode === 'both' || viewMode === 'usd') && proformaResult.summary.grand_total_usd > 0"
      class="glass-panel table-panel">
      <div class="table-banner usd-banner">
        <div class="banner-title">
          <el-icon>
            <Coin />
          </el-icon>
          <span>Proforma Invoice (USD) - Currency Unit: USD</span>
        </div>
        <div class="banner-tag">
          Grand Total: <span class="font-mono font-bold">${{ formatNumber(finalTotalUSD, 2) }}</span>
        </div>
      </div>

      <div class="horizontal-scroll-wrapper">
        <table class="proforma-table usd-theme">
          <thead>
            <!-- Level 1 Super Headers (Only shown when mixed VAT categories exist) -->
            <tr v-if="isMixedVAT" class="super-header-row">
              <th colspan="7" class="th-activity-group">CARGO ACTIVITY DETAILS</th>
              <th v-if="proformaResult.exclude_vat_columns.length > 0"
                :colspan="getVATColsColspan(proformaResult.exclude_vat_columns)" class="th-vat-group vat-11">
                INVOICE (exclude 1,1% VAT)
              </th>
              <th v-if="proformaResult.include_vat_columns.length > 0"
                :colspan="getVATColsColspan(proformaResult.include_vat_columns)" class="th-vat-group vat-standard">
                INVOICE (include 1,1% VAT)
              </th>
              <th class="th-total-group">TOTAL</th>
            </tr>

            <!-- Level 2 Column Headers -->
            <tr class="sub-header-row">
              <th class="col-seq" :rowspan="hasTripCol ? 2 : 1">No.</th>
              <th class="col-inst" :rowspan="hasTripCol ? 2 : 1">Instruction No.</th>
              <th class="col-or" :rowspan="hasTripCol ? 2 : 1">OR Number</th>
              <th class="col-route" :rowspan="hasTripCol ? 2 : 1">Route (From &rarr; To)</th>
              <th class="col-dates" :rowspan="hasTripCol ? 2 : 1">Date Trip</th>
              <th class="col-weight" :rowspan="hasTripCol ? 2 : 1">Weight (Kg)</th>
              <th class="col-val" :rowspan="hasTripCol ? 2 : 1">Value USD</th>

              <!-- Dynamic Exclude 1.1% VAT Columns -->
              <th v-for="col in proformaResult.exclude_vat_columns" :key="'usd-ex-' + col" class="col-charge"
                :class="{ 'vat-11-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Dynamic Include 11% VAT Columns -->
              <th v-for="col in proformaResult.include_vat_columns" :key="'usd-inc-' + col" class="col-charge"
                :class="{ 'vat-standard-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Row Total Column -->
              <th class="col-row-total" :rowspan="hasTripCol ? 2 : 1">TOTAL USD</th>
            </tr>

            <!-- Level 3 Sub-columns for per_trip charges (Collect / Delivery) -->
            <tr v-if="hasTripCol" class="sub-header-subrow">
              <template v-for="col in proformaResult.exclude_vat_columns" :key="'usd-sub-ex-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
              <template v-for="col in proformaResult.include_vat_columns" :key="'usd-sub-inc-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in proformaResult.rows" :key="'usd-row-' + row.activity_id" class="data-row">
              <td class="text-center font-mono">{{ idx + 1 }}</td>
              <td class="font-mono font-bold">{{ row.instruction_no }}</td>
              <td class="font-mono text-secondary">{{ row.or_number || '-' }}</td>
              <td>
                <span class="route-badge">{{ row.from }} &rarr; {{ row.to }}</span>
              </td>
              <td class="font-mono text-secondary">
                {{ formatDate(row.start) }} - {{ formatDate(row.due) }}
              </td>
              <td class="text-right font-mono">{{ formatNumber(row.chargeable_weight, 2) }}</td>
              <td class="text-right font-mono">
                ${{ formatNumber(row.value_usd, 2) }}
                <el-tooltip v-if="row.cur_amount" placement="top" raw-content>
                  <template #content>
                    <pre class="font-mono text-xs m-0"
                      style="margin: 0; font-family: monospace;">{{ row.cur_amount }}</pre>
                  </template>
                  <el-tag size="small" type="info" effect="plain" class="pointer"
                    style="cursor: pointer; margin-left: 4px; font-size: 10px; padding: 0 4px;">Valas</el-tag>
                </el-tooltip>
              </td>

              <!-- Dynamic Exclude 1.1% VAT Charge Values -->
              <template v-for="col in proformaResult.exclude_vat_columns"
                :key="'usd-val-ex-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges_usd[col], 'Collect')) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges_usd[col], 'Delivery')) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatCellCharge(getScalarChargeVal(row.charges_usd[col])) }}
                </td>
              </template>

              <!-- Dynamic Include 11% VAT Charge Values -->
              <template v-for="col in proformaResult.include_vat_columns"
                :key="'usd-val-inc-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges_usd[col], 'Collect')) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatCellCharge(getChargeTripVal(row.charges_usd[col], 'Delivery')) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                  {{ formatCellCharge(getScalarChargeVal(row.charges_usd[col])) }}
                </td>
              </template>

              <!-- Total USD per Activity Row -->
              <td class="text-right font-mono font-bold row-total-cell">
                {{ formatNumber(row.total_usd, 2) }}
              </td>
            </tr>
          </tbody>
          <tfoot>
            <!-- Row 1: SubTotal (for all charges) or Total (if no exclude VAT) -->
            <tr class="summary-row" :class="{ 'summary-has-vat': hasExcludeVAT }">
              <td colspan="6" class="text-center font-bold">
                &nbsp;
              </td>
              <td class="text-center font-bold">{{ hasExcludeVAT ? 'SubTotal' : 'Total' }}</td>

              <!-- Totals for Exclude 1.1% VAT Columns -->
              <template v-for="col in proformaResult.exclude_vat_columns" :key="'usd-tot-ex-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_usd[col], 'Collect'), 2) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_usd[col], 'Delivery'), 2) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals_usd[col]), 2) }}
                </td>
              </template>

              <!-- Totals for Include 11% VAT Columns -->
              <template v-for="col in proformaResult.include_vat_columns" :key="'usd-tot-inc-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_usd[col], 'Collect'), 2) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_usd[col], 'Delivery'), 2) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals_usd[col]), 2) }}
                </td>
              </template>

              <!-- Grand Total USD (SubTotal for all charges) -->
              <td class="text-right font-mono font-bold grand-total-cell">
                ${{ formatNumber(subtotalUSD, 2) }}
              </td>
            </tr>

            <!-- When hasExcludeVAT: 2 additional rows (VAT 1.1% and Total) to form the 3 rows -->
            <template v-if="hasExcludeVAT">
              <!-- Row 2: VAT 1.1% (hanya jenis charge yg ada di exclude_vat_columns dihitung VAT nya, dan Grand Total) -->
              <tr class="calc-footer-row vat-row">
                <td colspan="6" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-amber-600">VAT 1.1%</td>

                <!-- VAT 1.1% for Exclude VAT Columns -->
                <template v-for="col in proformaResult.exclude_vat_columns" :key="'usd-vat-ex-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColVatUSD(col, 'Collect'), 2) }}
                    </td>
                    <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColVatUSD(col, 'Delivery'), 2) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColVatUSD(col), 2) }}
                  </td>
                </template>

                <!-- VAT 1.1% for Include VAT Columns (not subject to VAT 1.1%) -->
                <template v-for="col in proformaResult.include_vat_columns" :key="'usd-vat-inc-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-</td>
                    <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-</td>
                  </template>
                  <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-
                  </td>
                </template>

                <!-- Grand Total VAT 1.1% -->
                <td class="text-right font-mono font-bold text-amber-600">
                  ${{ formatNumber(vatInUSD, 2) }}
                </td>
              </tr>

              <!-- Row 3: Total (untuk semua charges ditampilkan, dan Grand Total) -->
              <tr class="calc-footer-row total-row">
                <td colspan="6" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-primary">Total</td>

                <!-- Total for Exclude VAT Columns (Subtotal + VAT 1.1%) -->
                <template v-for="col in proformaResult.exclude_vat_columns" :key="'usd-totcol-ex-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColTotalUSD(col, 'Collect'), 2) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColTotalUSD(col, 'Delivery'), 2) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColTotalUSD(col), 2) }}
                  </td>
                </template>

                <!-- Total for Include VAT Columns (Subtotal as-is) -->
                <template v-for="col in proformaResult.include_vat_columns" :key="'usd-totcol-inc-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_usd[col], 'Collect'), 2) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_usd[col], 'Delivery'), 2) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary"
                    :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals_usd[col]), 2) }}
                  </td>
                </template>

                <!-- Grand Total -->
                <td class="text-right font-mono font-bold text-primary">
                  ${{ formatNumber(finalTotalUSD, 2) }}
                </td>
              </tr>
            </template>
          </tfoot>
        </table>
      </div>
    </div>

    <!-- Notice when USD Only selected for Bank Notes (IDR only) -->
    <div v-if="proformaResult && viewMode === 'usd' && proformaResult.summary.grand_total_usd === 0"
      class="glass-panel table-panel" style="padding: 40px; text-align: center;">
      <el-empty description="Bank Notes is configured for IDR charges only (charges_idr). Please switch to IDR view.">
        <el-button type="primary" size="small" @click="viewMode = 'idr'">Switch to IDR View</el-button>
      </el-empty>
    </div>

    <!-- Table 2: IDR Breakdown (Converted via Kurs / Exchange Rate) -->
    <div v-if="proformaResult && (viewMode === 'both' || viewMode === 'idr')" class="glass-panel table-panel idr-panel">
      <div class="table-banner idr-banner">
        <div class="banner-title">
          <el-icon>
            <Money />
          </el-icon>
          <span v-if="proformaResult.summary.grand_total_usd === 0">
            Proforma Invoice (IDR) - Currency Unit: IDR (Category Bank Notes)
          </span>
          <span v-else>
            Proforma Invoice (IDR) - Converted via Rate: Rp {{ formatNumber(proformaResult.exchange_rate) }}
          </span>
        </div>
        <div class="banner-tag">
          Grand Total: <span class="font-mono font-bold">Rp {{ formatNumber(finalTotalIDR) }}</span>
        </div>
      </div>

      <div class="horizontal-scroll-wrapper">
        <table class="proforma-table idr-theme">
          <thead>
            <!-- Level 1 Super Headers (Only shown when mixed VAT categories exist) -->
            <tr v-if="isMixedVAT" class="super-header-row">
              <th colspan="7" class="th-activity-group">CARGO ACTIVITY DETAILS</th>
              <th v-if="proformaResult.exclude_vat_columns.length > 0"
                :colspan="getVATColsColspan(proformaResult.exclude_vat_columns)" class="th-vat-group vat-11">
                INVOICE (exclude 1,1% VAT)
              </th>
              <th v-if="proformaResult.include_vat_columns.length > 0"
                :colspan="getVATColsColspan(proformaResult.include_vat_columns)" class="th-vat-group vat-standard">
                INVOICE (include 1,1% VAT)
              </th>
              <th class="th-total-group">TOTAL</th>
            </tr>

            <!-- Level 2 Column Headers -->
            <tr class="sub-header-row">
              <th class="col-seq" :rowspan="hasTripCol ? 2 : 1">No.</th>
              <th class="col-inst" :rowspan="hasTripCol ? 2 : 1">Instruction No.</th>
              <th class="col-or" :rowspan="hasTripCol ? 2 : 1">OR Number</th>
              <th class="col-route" :rowspan="hasTripCol ? 2 : 1">Route (From &rarr; To)</th>
              <th class="col-dates" :rowspan="hasTripCol ? 2 : 1">Date Trip</th>
              <th class="col-weight" :rowspan="hasTripCol ? 2 : 1">Weight (Kg)</th>
              <th class="col-val" :rowspan="hasTripCol ? 2 : 1">Value USD</th>

              <!-- Dynamic Exclude 1.1% VAT Columns -->
              <th v-for="col in proformaResult.exclude_vat_columns" :key="'idr-ex-' + col" class="col-charge"
                :class="{ 'vat-11-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Dynamic Include 11% VAT Columns -->
              <th v-for="col in proformaResult.include_vat_columns" :key="'idr-inc-' + col" class="col-charge"
                :class="{ 'vat-standard-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                {{ col }}
              </th>

              <!-- Row Total Column -->
              <th class="col-row-total" :rowspan="hasTripCol ? 2 : 1">TOTAL</th>
            </tr>

            <!-- Level 3 Sub-columns for per_trip charges (Collect / Delivery) -->
            <tr v-if="hasTripCol" class="sub-header-subrow">
              <template v-for="col in proformaResult.exclude_vat_columns" :key="'idr-sub-ex-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
              <template v-for="col in proformaResult.include_vat_columns" :key="'idr-sub-inc-' + col">
                <template v-if="isTripCol(col)">
                  <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Collect</th>
                  <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Delivery</th>
                </template>
              </template>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in proformaResult.rows" :key="'idr-row-' + row.activity_id" class="data-row">
              <td class="text-center font-mono">{{ idx + 1 }}</td>
              <td class="font-mono font-bold">{{ row.instruction_no }}</td>
              <td class="font-mono text-secondary">{{ row.or_number || '-' }}</td>
              <td>
                <span class="route-badge">{{ row.from }} &rarr; {{ row.to }}</span>
              </td>
              <td class="font-mono text-secondary">
                {{ formatDate(row.start) }} - {{ formatDate(row.due) }}
              </td>
              <td class="text-right font-mono">{{ formatNumber(row.chargeable_weight, 2) }}</td>
              <td class="text-right font-mono">
                ${{ formatNumber(row.value_usd, 2) }}
                <el-tooltip v-if="row.cur_amount" placement="top" raw-content>
                  <template #content>
                    <pre class="font-mono text-xs m-0"
                      style="margin: 0; font-family: monospace;">{{ row.cur_amount }}</pre>
                  </template>
                  <el-tag size="small" type="info" effect="plain" class="pointer"
                    style="cursor: pointer; margin-left: 4px; font-size: 10px; padding: 0 4px;">Valas</el-tag>
                </el-tooltip>
              </td>

              <!-- Dynamic Exclude 1.1% VAT Charge Values (IDR) -->
              <template v-for="col in proformaResult.exclude_vat_columns"
                :key="'idr-val-ex-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatCellChargeIDR(getChargeTripVal(row.charges_idr?.[col], 'Collect')) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatCellChargeIDR(getChargeTripVal(row.charges_idr?.[col], 'Delivery')) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatCellChargeIDR(getScalarChargeVal(row.charges_idr?.[col])) }}
                </td>
              </template>

              <!-- Dynamic Include 11% VAT Charge Values (IDR) -->
              <template v-for="col in proformaResult.include_vat_columns"
                :key="'idr-val-inc-' + col + '-' + row.activity_id">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatCellChargeIDR(getChargeTripVal(row.charges_idr?.[col], 'Collect')) }}
                  </td>
                  <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatCellChargeIDR(getChargeTripVal(row.charges_idr?.[col], 'Delivery')) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                  <div
                    v-if="col.toLowerCase().includes('insurance') && row.insurance_details && row.insurance_details.length > 0"
                    class="flex items-center justify-end gap-1"
                    style="display: flex; align-items: center; justify-content: flex-end; gap: 4px;">
                    <span>{{ formatCellChargeIDR(getScalarChargeVal(row.charges_idr?.[col])) }}</span>
                    <el-popover placement="left" :width="450" trigger="hover">
                      <template #reference>
                        <el-tag size="small" type="warning" effect="dark" class="pointer"
                          style="cursor: pointer; font-size: 10px; padding: 0 4px; height: 18px; line-height: 18px;">Detail</el-tag>
                      </template>
                      <div>
                        <div class="font-bold text-xs mb-2 text-primary" style="font-weight: bold; margin-bottom: 8px;">
                          Insurance Breakdown ({{ row.instruction_no }})</div>
                        <table class="w-full text-xs font-mono border-collapse"
                          style="width: 100%; border-collapse: collapse; font-size: 11px;">
                          <thead>
                            <tr
                              style="border-bottom: 1px solid var(--border-color, #e2e8f0); text-align: left; opacity: 0.8;">
                              <th style="padding: 4px 6px;">Cur</th>
                              <th style="padding: 4px 6px; text-align: right;">Amount</th>
                              <th style="padding: 4px 6px; text-align: right;">Kurs</th>
                              <th style="padding: 4px 6px; text-align: right;">Nilai IDR</th>
                              <th style="padding: 4px 6px; text-align: right;">Insurance (IDR)</th>
                            </tr>
                          </thead>
                          <tbody>
                            <tr v-for="ins in row.insurance_details" :key="ins.currency_code"
                              style="border-bottom: 1px dashed rgba(150, 150, 150, 0.2);">
                              <td style="padding: 4px 6px; font-weight: bold;">{{ ins.currency_code }}</td>
                              <td style="padding: 4px 6px; text-align: right;">{{ formatNumber(ins.amount, 2) }}</td>
                              <td style="padding: 4px 6px; text-align: right;">{{ formatNumber(ins.exchange_rate, 2) }}
                              </td>
                              <td style="padding: 4px 6px; text-align: right;">{{ formatNumber(ins.amount_idr, 0) }}
                              </td>
                              <td
                                style="padding: 4px 6px; text-align: right; font-weight: bold; color: var(--el-color-primary, #409eff);">
                                {{ formatNumber(ins.insurance_amount_idr, 0) }}</td>
                            </tr>
                          </tbody>
                          <tfoot>
                            <tr style="border-top: 1px solid var(--border-color, #e2e8f0); font-weight: bold;">
                              <td colspan="4" style="padding: 4px 6px; text-align: right;">Total Insurance:</td>
                              <td style="padding: 4px 6px; text-align: right; color: var(--el-color-primary, #409eff);">
                                {{ formatCellChargeIDR(getScalarChargeVal(row.charges_idr?.[col])) }}
                              </td>
                            </tr>
                          </tfoot>
                        </table>
                      </div>
                    </el-popover>
                  </div>
                  <template v-else>
                    {{ formatCellChargeIDR(getScalarChargeVal(row.charges_idr?.[col])) }}
                  </template>
                </td>
              </template>

              <!-- Total IDR per Activity Row -->
              <td class="text-right font-mono font-bold row-total-cell">
                Rp {{ formatNumber(row.total_idr) }}
              </td>
            </tr>
          </tbody>
          <tfoot>
            <!-- Row 1: SubTotal (for all charges) or Total (if no exclude VAT) -->
            <tr class="summary-row" :class="{ 'summary-has-vat': hasExcludeVAT }">
              <td colspan="6" class="text-center font-bold">
                &nbsp;
              </td>
              <td class="text-center font-bold">{{ hasExcludeVAT ? 'SubTotal' : 'Total' }}</td>

              <!-- Totals for Exclude 1.1% VAT Columns (IDR) -->
              <template v-for="col in proformaResult.exclude_vat_columns" :key="'idr-tot-ex-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_idr[col], 'Collect')) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_idr[col], 'Delivery')) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals_idr[col])) }}
                </td>
              </template>

              <!-- Totals for Include 11% VAT Columns (IDR) -->
              <template v-for="col in proformaResult.include_vat_columns" :key="'idr-tot-inc-' + col">
                <template v-if="isTripCol(col)">
                  <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_idr[col], 'Collect')) }}
                  </td>
                  <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_idr[col], 'Delivery')) }}
                  </td>
                </template>
                <td v-else class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                  {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals_idr[col])) }}
                </td>
              </template>

              <!-- Grand Total IDR (SubTotal untuk semua charges, Grand Total) -->
              <td class="text-right font-mono font-bold grand-total-cell">
                Rp {{ formatNumber(subtotalIDR) }}
              </td>
            </tr>

            <!-- When hasExcludeVAT: 2 additional rows (VAT 1.1% and Total) to form the 3 rows -->
            <template v-if="hasExcludeVAT">
              <!-- Row 2: VAT 1.1% (hanya jenis charge yg ada di exclude_vat_columns dihitung VAT nya, dan Grand Total) -->
              <tr class="calc-footer-row vat-row">
                <td colspan="6" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-amber-600">VAT 1.1%</td>

                <!-- VAT 1.1% for Exclude VAT Columns -->
                <template v-for="col in proformaResult.exclude_vat_columns" :key="'idr-vat-ex-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColVatIDR(col, 'Collect')) }}
                    </td>
                    <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColVatIDR(col, 'Delivery')) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColVatIDR(col)) }}
                  </td>
                </template>

                <!-- VAT 1.1% for Include VAT Columns (not subject to VAT 1.1%) -->
                <template v-for="col in proformaResult.include_vat_columns" :key="'idr-vat-inc-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-</td>
                    <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-</td>
                  </template>
                  <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">-
                  </td>
                </template>

                <!-- Grand Total VAT 1.1% -->
                <td class="text-right font-mono font-bold text-amber-600">
                  Rp {{ formatNumber(vatInIDR) }}
                </td>
              </tr>

              <!-- Row 3: Total (untuk semua charges ditampilkan, dan Grand Total) -->
              <tr class="calc-footer-row total-row">
                <td colspan="6" class="text-center font-bold">&nbsp;</td>
                <td class="text-center font-bold text-primary">Total</td>

                <!-- Total for Exclude VAT Columns (Subtotal + VAT 1.1%) -->
                <template v-for="col in proformaResult.exclude_vat_columns" :key="'idr-totcol-ex-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColTotalIDR(col, 'Collect')) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColTotalIDR(col, 'Delivery')) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                    {{ formatNumber(getColTotalIDR(col)) }}
                  </td>
                </template>

                <!-- Total for Include VAT Columns (Subtotal as-is) -->
                <template v-for="col in proformaResult.include_vat_columns" :key="'idr-totcol-inc-' + col">
                  <template v-if="isTripCol(col)">
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_idr[col], 'Collect')) }}
                    </td>
                    <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getChargeTripVal(proformaResult.summary.column_totals_idr[col], 'Delivery')) }}
                    </td>
                  </template>
                  <td v-else class="text-right font-mono font-bold text-primary"
                    :class="{ 'vat-standard-bg': isMixedVAT }">
                    {{ formatNumber(getScalarChargeVal(proformaResult.summary.column_totals_idr[col])) }}
                  </td>
                </template>

                <!-- Grand Total -->
                <td class="text-right font-mono font-bold text-primary">
                  Rp {{ formatNumber(finalTotalIDR) }}
                </td>
              </tr>
            </template>
          </tfoot>
        </table>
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
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import axios from 'axios'
import { ElMessage } from 'element-plus'
import {
  DocumentChecked,
  Cpu,
  Refresh,
  Coin,
  Money,
  Download,
  ArrowLeft,
  ArrowRight,
} from '@element-plus/icons-vue'
import { clientService } from '@/services/client.service'
import { proformaService } from '@/services/proforma.service'
import { useQuerySync } from '@/composables/useQuerySync'
import { useResponsive } from '@/composables/useResponsive'
import type { Client } from '@/types/client'
import type { ProformaFilter, ProformaResult, ProformaActivityRow } from '@/types/proforma'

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
const clients = ref<Client[]>([])
const clientLoading = ref(false)
const clientPage = ref(1)
const clientTotal = ref(0)
const clientSearch = ref('')
const selectedClient = ref<Client | null>(null)
const totalClientPages = computed(() => Math.max(1, Math.ceil(clientTotal.value / 10)))

const proformaResult = ref<ProformaResult | null>(null)

const initialClientId =
  props.initialClientId ?? getQueryNumber('client_id') ?? null
const initialClientName =
  props.initialClientName || getQueryString('client_name') || getQueryString('client') || ''
const initialStart =
  props.initialStart || getQueryString('start_date') || getQueryString('start') || ''
const initialDue =
  props.initialDue || getQueryString('due_date') || getQueryString('due') || ''
const initialRate =
  getQueryNumber('exchange_rate') || getQueryNumber('rate') || 17717
const initialViewMode =
  (getQueryString('view_mode') || getQueryString('view') || 'both') as 'both' | 'usd' | 'idr'

const viewMode = ref<'both' | 'usd' | 'idr'>(
  ['both', 'usd', 'idr'].includes(initialViewMode) ? initialViewMode : 'both'
)

const filter = ref<ProformaFilter>({
  client_id: initialClientId,
  client_name: initialClientName,
  start_date: initialStart,
  due_date: initialDue,
  exchange_rate: initialRate,
})

const dateRange = ref<[string, string] | null>(
  initialStart || initialDue ? [initialStart || '', initialDue || ''] : null
)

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
  if (val && val.length === 2) {
    filter.value.start_date = val[0]
    filter.value.due_date = val[1]
  } else {
    filter.value.start_date = ''
    filter.value.due_date = ''
  }
  syncUrl()
}

const syncUrl = () => {
  syncQuery(
    {
      client_id: filter.value.client_id,
      client_name: filter.value.client_name,
      start_date: filter.value.start_date,
      due_date: filter.value.due_date,
      exchange_rate: filter.value.exchange_rate,
      view_mode: viewMode.value,
      client: undefined,
      start: undefined,
      due: undefined,
      rate: undefined,
      view: undefined,
    },
    {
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

const sumActivityValues = computed(() => {
  if (!proformaResult.value) return 0
  return proformaResult.value.rows.reduce((sum, r) => sum + (r.value_usd || 0), 0)
})

// Auto-detect VAT inclusion categorization
const hasExcludeVAT = computed(() => {
  if (!proformaResult.value) return false
  return proformaResult.value.exclude_vat_columns.length > 0
})

const isMixedVAT = computed(() => {
  if (!proformaResult.value) return false
  return (
    proformaResult.value.exclude_vat_columns.length > 0 &&
    proformaResult.value.include_vat_columns.length > 0
  )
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

// Per-column VAT 1.1% and Total helpers for USD
function getColVatUSD(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = proformaResult.value.summary?.column_totals_usd?.[col]
  let colVal = 0
  if (subCol) {
    colVal = getChargeTripVal(rawVal, subCol)
  } else {
    colVal = getScalarChargeVal(rawVal)
  }
  return Math.round(colVal * 0.011 * 100) / 100
}

function getColTotalUSD(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = proformaResult.value.summary?.column_totals_usd?.[col]
  let colVal = 0
  if (subCol) {
    colVal = getChargeTripVal(rawVal, subCol)
  } else {
    colVal = getScalarChargeVal(rawVal)
  }
  return Math.round((colVal + getColVatUSD(col, subCol)) * 100) / 100
}

// Subtotal, VAT 1.1%, and Total calculations for USD
const subtotalUSD = computed(() => {
  if (!proformaResult.value) return 0
  return proformaResult.value.summary.grand_total_usd
})

const vatInUSD = computed(() => {
  if (!proformaResult.value) return 0
  const sum = (proformaResult.value.exclude_vat_columns || []).reduce((s, col) => {
    if (isTripCol(col)) {
      return s + getColVatUSD(col, 'Collect') + getColVatUSD(col, 'Delivery')
    }
    return s + getColVatUSD(col)
  }, 0)
  return Math.round(sum * 100) / 100
})

const finalTotalUSD = computed(() => {
  if (!proformaResult.value) return 0
  if (hasExcludeVAT.value) {
    return Math.round((subtotalUSD.value + vatInUSD.value) * 100) / 100
  }
  return subtotalUSD.value
})

// Per-column VAT 1.1% and Total helpers for IDR
function getColVatIDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = proformaResult.value.summary?.column_totals_idr?.[col]
  let colVal = 0
  if (subCol) {
    colVal = getChargeTripVal(rawVal, subCol)
  } else {
    colVal = getScalarChargeVal(rawVal)
  }
  return Math.ceil(colVal * 0.011)
}

function getColTotalIDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!proformaResult.value) return 0
  const rawVal = proformaResult.value.summary?.column_totals_idr?.[col]
  let colVal = 0
  if (subCol) {
    colVal = getChargeTripVal(rawVal, subCol)
  } else {
    colVal = getScalarChargeVal(rawVal)
  }
  return colVal + getColVatIDR(col, subCol)
}

// Subtotal, VAT 1.1%, and Total calculations for IDR
const subtotalIDR = computed(() => {
  if (!proformaResult.value) return 0
  return proformaResult.value.summary.grand_total_idr
})

const vatInIDR = computed(() => {
  if (!proformaResult.value) return 0
  return (proformaResult.value.exclude_vat_columns || []).reduce((s, col) => {
    if (isTripCol(col)) {
      return s + getColVatIDR(col, 'Collect') + getColVatIDR(col, 'Delivery')
    }
    return s + getColVatIDR(col)
  }, 0)
})

const finalTotalIDR = computed(() => {
  if (!proformaResult.value) return 0
  if (hasExcludeVAT.value) {
    return subtotalIDR.value + vatInIDR.value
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
    const res = await clientService.list({ page, limit: 10, search }, controller.signal)
    if (res.data && res.data.items) {
      let items = res.data.items
      clientPage.value = res.data.page || page
      clientTotal.value = res.data.total || 0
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

function handleClientSearch(query: string) {
  fetchClients(1, query)
}

function handleClientClear() {
  selectedClient.value = null
  filter.value.client_id = null
  filter.value.client_name = ''
  fetchClients(1, '')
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

function handleClientChange(clientId: number | null) {
  if (!clientId) {
    selectedClient.value = null
    filter.value.client_name = ''
    return
  }
  const found = clients.value.find((c) => c.client_id === clientId)
  if (found) {
    selectedClient.value = found
    filter.value.client_name = found.nama
  }
}

async function handleGenerate() {
  if (!filter.value.start_date || !filter.value.due_date) {
    ElMessage.warning('Please select Due Date Range')
    return
  }
  if (!filter.value.client_id && !filter.value.client_name) {
    ElMessage.warning('Please select a Client')
    return
  }

  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController

  loading.value = true
  try {
    const res = await proformaService.generate(filter.value, controller.signal)
    if (res.status && res.data) {
      proformaResult.value = res.data

      // For Bank Notes or IDR-only proforma, automatically switch viewMode to 'idr'
      if (res.data.summary.grand_total_usd === 0 && res.data.summary.grand_total_idr > 0) {
        viewMode.value = 'idr'
      } else if (res.data.summary.grand_total_idr === 0 && res.data.summary.grand_total_usd > 0) {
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
    start_date: '',
    due_date: '',
    exchange_rate: 17717,
  }
  proformaResult.value = null
  viewMode.value = 'both'
  dateRange.value = null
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

function formatCellCharge(val: number | undefined): string {
  if (val === undefined || val === null || val === 0) return '-'
  return formatNumber(val, 2)
}

function formatCellChargeIDR(val: number | undefined): string {
  if (val === undefined || val === null || val === 0) return '-'
  return formatNumber(val, 0)
}

function exportToExcel() {
  if (!proformaResult.value) return

  const res = proformaResult.value
  let csvContent = 'data:text/csv;charset=utf-8,'

  const exCols = res.exclude_vat_columns
  const incCols = res.include_vat_columns
  const isIDROnly = res.summary.grand_total_usd === 0

  const expandCols = (cols: string[], prefix = '') => {
    const headers: string[] = []
    for (const c of cols) {
      if (isTripCol(c)) {
        headers.push(`${prefix}${c} (Collect)`, `${prefix}${c} (Delivery)`)
      } else {
        headers.push(`${prefix}${c}`)
      }
    }
    return headers
  }

  const getRowChargeVals = (r: ProformaActivityRow, cols: string[], isUSD: boolean) => {
    const vals: any[] = []
    const charges = isUSD ? r.charges_usd : r.charges_idr
    for (const c of cols) {
      if (isTripCol(c)) {
        vals.push(getChargeTripVal(charges?.[c], 'Collect'), getChargeTripVal(charges?.[c], 'Delivery'))
      } else {
        vals.push(getScalarChargeVal(charges?.[c]))
      }
    }
    return vals
  }

  const getSummaryChargeVals = (cols: string[], isUSD: boolean) => {
    const vals: any[] = []
    const summaryTotals = isUSD ? res.summary.column_totals_usd : res.summary.column_totals_idr
    for (const c of cols) {
      if (isTripCol(c)) {
        vals.push(getChargeTripVal(summaryTotals?.[c], 'Collect'), getChargeTripVal(summaryTotals?.[c], 'Delivery'))
      } else {
        vals.push(getScalarChargeVal(summaryTotals?.[c]))
      }
    }
    return vals
  }

  if (isIDROnly || viewMode.value === 'idr') {
    // Export IDR Proforma Invoice
    const superHeader = [
      'No',
      'Instruction No',
      'OR Number',
      'From',
      'To',
      'Start Date',
      'Due Date',
      'Weight (Kg)',
      'Value USD',
      ...expandCols(exCols, '[Exclude 1.1% VAT (IDR)] '),
      ...expandCols(incCols, '[Include 11% VAT (IDR)] '),
      'TOTAL IDR',
    ]
    csvContent += superHeader.map((h) => `"${h}"`).join(',') + '\r\n'

    // Rows
    res.rows.forEach((r, idx) => {
      const rowVals = [
        idx + 1,
        r.instruction_no,
        r.or_number || '',
        r.from,
        r.to,
        r.start || '',
        r.due || '',
        r.chargeable_weight,
        r.value_usd,
        ...getRowChargeVals(r, exCols, false),
        ...getRowChargeVals(r, incCols, false),
        r.total_idr,
      ]
      csvContent += rowVals.map((v) => `"${v}"`).join(',') + '\r\n'
    })

    // Summary row
    const summaryVals = [
      'TOTAL IDR',
      '',
      '',
      '',
      '',
      '',
      '',
      '',
      sumActivityValues.value,
      ...getSummaryChargeVals(exCols, false),
      ...getSummaryChargeVals(incCols, false),
      res.summary.grand_total_idr,
    ]
    csvContent += summaryVals.map((v) => `"${v}"`).join(',') + '\r\n'
  } else {
    // Export Combined / USD Breakdown
    const superHeader = [
      'No',
      'Instruction No',
      'OR Number',
      'From',
      'To',
      'Start Date',
      'Due Date',
      'Weight (Kg)',
      'Value USD',
      ...expandCols(exCols, '[Exclude 1.1% VAT USD] '),
      ...expandCols(incCols, '[Include 11% VAT USD] '),
      'TOTAL USD',
      ...expandCols(exCols, '[Exclude 1.1% VAT IDR] '),
      ...expandCols(incCols, '[Include 11% VAT IDR] '),
      'TOTAL IDR',
    ]
    csvContent += superHeader.map((h) => `"${h}"`).join(',') + '\r\n'

    // Rows
    res.rows.forEach((r, idx) => {
      const rowVals = [
        idx + 1,
        r.instruction_no,
        r.or_number || '',
        r.from,
        r.to,
        r.start || '',
        r.due || '',
        r.chargeable_weight,
        r.value_usd,
        ...getRowChargeVals(r, exCols, true),
        ...getRowChargeVals(r, incCols, true),
        r.total_usd,
        ...getRowChargeVals(r, exCols, false),
        ...getRowChargeVals(r, incCols, false),
        r.total_idr,
      ]
      csvContent += rowVals.map((v) => `"${v}"`).join(',') + '\r\n'
    })

    // Summary row
    const summaryVals = [
      'TOTAL',
      '',
      '',
      '',
      '',
      '',
      '',
      '',
      sumActivityValues.value,
      ...getSummaryChargeVals(exCols, true),
      ...getSummaryChargeVals(incCols, true),
      res.summary.grand_total_usd,
      ...getSummaryChargeVals(exCols, false),
      ...getSummaryChargeVals(incCols, false),
      res.summary.grand_total_idr,
    ]
    csvContent += summaryVals.map((v) => `"${v}"`).join(',') + '\r\n'
  }

  const encodedUri = encodeURI(csvContent)
  const link = document.createElement('a')
  link.setAttribute('href', encodedUri)
  link.setAttribute('download', `proforma_${res.client_name || 'report'}_${res.start_date}_${res.due_date}.csv`)
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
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
      filter.value.start_date = sDate
      filter.value.due_date = dDate
      filter.value.exchange_rate = rate
      viewMode.value = vm
      dateRange.value = sDate || dDate ? [sDate, dDate] : null
      if ((cId || cName) && sDate && dDate) {
        await handleGenerate()
      }
    }
  }
)

onMounted(async () => {
  await fetchClients()
  if (filter.value.client_id && !selectedClient.value) {
    const found = clients.value.find((c) => c.client_id === filter.value.client_id)
    if (found) {
      selectedClient.value = found
      filter.value.client_name = found.nama
    } else {
      try {
        const cRes = await clientService.get(filter.value.client_id)
        const clientData = cRes.data
        if (clientData) {
          selectedClient.value = clientData
          filter.value.client_name = clientData.nama
          if (!clients.value.some((c) => c.client_id === clientData.client_id)) {
            clients.value = [clientData, ...clients.value]
          }
        }
      } catch {
        // ignore
      }
    }
  }
  // Auto-generate if props or URL query were passed
  if ((filter.value.client_id || filter.value.client_name) && filter.value.start_date && filter.value.due_date) {
    await handleGenerate()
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
  grid-template-columns: minmax(200px, 1.2fr) minmax(280px, 1.6fr) minmax(180px, 1fr) auto;
  gap: 16px;
  align-items: flex-end;
}

.filter-item-daterange {
  min-width: 260px;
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
  color: #fef08a !important;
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
  background-color: rgba(234, 179, 8, 0.2) !important;
  color: #fef08a !important;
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
</style>
