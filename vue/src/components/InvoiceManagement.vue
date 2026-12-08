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
            <p class="subtitle">Review, search, inspect finalized frozen invoices, and export invoice documents</p>
          </div>
        </div>
      </div>

      <div class="filter-grid">
        <div class="filter-item">
          <label class="filter-label">Invoice Number</label>
          <el-input v-model="filter.invoice_number" placeholder="Search invoice number..." clearable tabindex="1"
            @keyup.enter="loadInvoices" @clear="loadInvoices">
            <template #prefix>
              <el-icon>
                <Search />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">Bill To / Client</label>
          <el-input v-model="filter.client_name" placeholder="Search bill to or client..." clearable tabindex="2"
            @keyup.enter="loadInvoices" @clear="loadInvoices">
            <template #prefix>
              <el-icon>
                <OfficeBuilding />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">Period (e.g. Juni 2026)</label>
          <el-input v-model="filter.period" placeholder="Search period..." clearable tabindex="3"
            @keyup.enter="loadInvoices" @clear="loadInvoices">
            <template #prefix>
              <el-icon>
                <Calendar />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-actions">
          <el-button type="primary" :loading="loading" @click="loadInvoices">
            <el-icon>
              <Search />
            </el-icon>
            Search
          </el-button>
          <el-button @click="resetFilter">
            <el-icon>
              <Refresh />
            </el-icon>
            Reset
          </el-button>
        </div>
      </div>
    </div>

    <!-- Invoices List Table -->
    <div class="glass-panel table-panel">
      <div class="table-header-toolbar">
        <div class="table-title">
          <span class="font-bold">Finalized Invoices ({{ totalInvoices }})</span>
        </div>
        <div class="toolbar-actions">
          <el-button size="small" :loading="loading" @click="loadInvoices">
            <el-icon>
              <Refresh />
            </el-icon>
            Refresh
          </el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="invoices" style="width: 100%" class="custom-table" stripe border>
        <el-table-column type="index" :index="(i: number) => ((filter.page || 1) - 1) * (filter.limit || 20) + i + 1"
          label="No." width="60" align="center" />

        <el-table-column prop="invoice_number" label="Invoice No." min-width="170">
          <template #default="{ row }">
            <span class="font-mono font-bold text-primary">{{ row.invoice_number }}</span>
          </template>
        </el-table-column>

        <el-table-column prop="period" label="Period" min-width="130">
          <template #default="{ row }">
            <el-tag size="small" effect="dark" type="info">{{ row.period }}</el-tag>
          </template>
        </el-table-column>

        <el-table-column label="Bill To / Client" min-width="190">
          <template #default="{ row }">
            <div>
              <span class="font-bold">{{ row.bill_to || row.client_name }}</span>
              <div v-if="row.bill_to && row.client_name && row.bill_to !== row.client_name"
                class="text-xs text-secondary" style="margin-top: 2px;">
                Client: <span class="font-medium">{{ row.client_name }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="Period Dates" min-width="190">
          <template #default="{ row }">
            <span class="font-mono text-secondary text-xs">
              {{ formatDate(row.start_date) }} &rarr; {{ formatDate(row.due_date) }}
            </span>
          </template>
        </el-table-column>

        <!-- <el-table-column prop="total_activities" label="Activities" width="110" align="center">
          <template #default="{ row }">
            <el-tag size="small" effect="plain" type="success" round>
              {{ row.total_activities }} acts
            </el-tag>
          </template>
        </el-table-column>
 hid -->
        <el-table-column prop="currency" label="Currency" width="90" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="row.currency === 'USD' ? 'success' : 'warning'" effect="dark">
              {{ row.currency }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="Grand Total" min-width="180" align="right">
          <template #default="{ row }">
            <div class="font-mono font-bold text-primary">
              {{ row.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.grand_total, row.currency === 'USD' ? 2 : 0)
              }}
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

        <el-table-column label="Actions" width="220" align="center" fixed="right">
          <template #default="{ row }">
            <el-button-group>
              <el-button type="primary" size="small" plain title="View frozen invoice matrix detail table"
                @click="viewInvoiceDetails(row.id)">
                <el-icon>
                  <View />
                </el-icon>
                &nbsp;Detail
              </el-button>
              <el-button type="success" size="small" plain title="Document Preview" @click="openPrintPreview(row.id)">
                <el-icon>
                  <Document />
                </el-icon>
                &nbsp;Preview
              </el-button>
              <el-button v-if="canDeleteInvoice" type="danger" size="small" plain title="Delete invoice"
                :disabled="!isOnline" @click="confirmDelete(row)">
                <el-icon>
                  <Delete />
                </el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination -->
      <div class="pagination-wrapper">
        <el-pagination v-model:current-page="filter.page" v-model:page-size="filter.limit" :page-sizes="[10, 20, 50]"
          :total="totalInvoices" :layout="paginationLayout" @size-change="loadInvoices"
          @current-change="loadInvoices" />
      </div>
    </div>

    <!-- Invoice Detail Drawer: Matrix Table same like Proforma -->
    <el-drawer v-model="detailDrawerVisible" size="92%"
      :title="`Invoice Details: ${activeInvoice?.invoice_number || ''}`" destroy-on-close class="invoice-detail-drawer">
      <div v-if="detailLoading" v-loading="true" style="min-height: 240px;" />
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
            <span class="label">Bill To</span>
            <span class="val font-bold">{{ activeInvoice.bill_to || activeInvoice.client_name }}</span>
          </div>
          <div v-if="activeInvoice.client_name && activeInvoice.bill_to !== activeInvoice.client_name"
            class="dashboard-card glass-panel meta-card">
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
              {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.grand_total,
                activeInvoice.currency === 'USD' ? 2 : 0) }}
            </span>
            <span v-if="activeInvoice.currency === 'USD' && activeInvoice.grand_total_idr"
              class="font-mono text-xs text-secondary">
              (Rp {{ formatNumber(activeInvoice.grand_total_idr, 0) }})
            </span>
          </div>
        </div>

        <!-- Action Bar: Print Preview Button inside Drawer -->
        <div class="drawer-action-bar">
          <el-button type="primary" size="default" @click="openPrintPreview(activeInvoice.id)">
            <el-icon>
              <Printer />
            </el-icon>
            &nbsp;Document Preview
          </el-button>
        </div>

        <!-- Matrix Proforma-Style Table Container -->
        <div class="glass-panel table-panel matrix-panel" :class="{ 'idr-panel': activeInvoice.currency === 'IDR' }">
          <div class="table-banner" :class="activeInvoice.currency === 'IDR' ? 'idr-banner' : 'usd-banner'">
            <div class="banner-title">
              <el-icon>
                <Coin v-if="activeInvoice.currency === 'USD'" />
                <Money v-else />
              </el-icon>
              <span>Finalized Invoice ({{ activeInvoice.currency }}) - Unit: {{ activeInvoice.currency }}</span>
              <span v-if="activeInvoice.currency === 'USD' && activeInvoice.exchange_rate">
                &bull; Kurs: Rp {{ formatNumber(activeInvoice.exchange_rate) }}
              </span>
            </div>
            <div class="banner-tag">
              Grand Total:
              <span class="font-mono font-bold">
                {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.grand_total,
                  activeInvoice.currency === 'USD' ? 2 : 0) }}
              </span>
              <span v-if="activeInvoice.currency === 'USD' && activeInvoice.grand_total_idr"
                class="text-secondary font-mono" style="margin-left: 8px; font-size: 12px;">
                (Rp {{ formatNumber(activeInvoice.grand_total_idr, 0) }})
              </span>
            </div>
          </div>

          <div class="horizontal-scroll-wrapper">
            <table class="proforma-table" :class="activeInvoice.currency === 'IDR' ? 'idr-theme' : 'usd-theme'">
              <thead>
                <!-- Super Headers (Mixed VAT) -->
                <tr v-if="isMixedVAT" class="super-header-row">
                  <th colspan="8" class="th-activity-group">CARGO ACTIVITY DETAILS</th>
                  <th v-if="noVATCols.length > 0" :colspan="getVATColsColspan(noVATCols)"
                    class="th-vat-group vat-novat">
                    INVOICE (Non VAT)
                  </th>
                  <th v-if="vat11Cols.length > 0" :colspan="getVATColsColspan(vat11Cols)" class="th-vat-group vat-11">
                    INVOICE (VAT 1,1%)
                  </th>
                  <th v-if="vatStandardCols.length > 0" :colspan="getVATColsColspan(vatStandardCols)"
                    class="th-vat-group vat-standard">
                    INVOICE (VAT 11%)
                  </th>
                  <th class="th-total-group">TOTAL</th>
                </tr>

                <!-- Column Headers -->
                <tr class="sub-header-row">
                  <th class="col-seq" :rowspan="hasTripCol ? 2 : 1">No.</th>
                  <th class="col-inst" :rowspan="hasTripCol ? 2 : 1">Instruction No.</th>
                  <th class="col-or" :rowspan="hasTripCol ? 2 : 1">OR Number</th>
                  <th class="col-commodity" :rowspan="hasTripCol ? 2 : 1">Commodity</th>
                  <th class="col-route" :rowspan="hasTripCol ? 2 : 1">Route (From &rarr; To)</th>
                  <th class="col-dates" :rowspan="hasTripCol ? 2 : 1">Date Trip</th>
                  <th class="col-weight" :rowspan="hasTripCol ? 2 : 1">Weight (Kg)</th>
                  <th class="col-val" :rowspan="hasTripCol ? 2 : 1">Value ({{ activeInvoice.currency }})</th>

                  <!-- Dynamic Non VAT Columns -->
                  <th v-for="col in noVATCols" :key="'novat-' + col" class="col-charge"
                    :class="{ 'vat-novat-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                    :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                    {{ col }}
                  </th>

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

                  <!-- Row Total Column -->
                  <th class="col-row-total" :rowspan="hasTripCol ? 2 : 1">TOTAL ({{ activeInvoice.currency }})</th>
                </tr>

                <!-- Sub-columns for per_trip charges (Collect / Delivery) -->
                <tr v-if="hasTripCol" class="sub-header-subrow">
                  <template v-for="col in noVATCols" :key="'sub-novat-' + col">
                    <template v-if="isTripCol(col)">
                      <th class="sub-col-header" :class="{ 'vat-novat-cell': isMixedVAT }">Collect</th>
                      <th class="sub-col-header" :class="{ 'vat-novat-cell': isMixedVAT }">Delivery</th>
                    </template>
                  </template>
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
                </tr>
              </thead>
              <tbody>
                <tr v-for="(row, idx) in activeInvoice.details || []" :key="'row-' + row.id" class="data-row">
                  <td class="text-center font-mono">{{ idx + 1 }}</td>
                  <td class="font-mono font-bold">{{ row.instruction_no }}</td>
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
                    <span class="route-badge">{{ row.from }} &rarr; {{ row.to }}</span>
                  </td>
                  <td class="font-mono text-secondary">
                    {{ formatDate(row.start) }} - {{ formatDate(row.due) }}
                  </td>
                  <td class="text-right font-mono">{{ formatNumber(row.chargeable_weight, 2) }}</td>
                  <td class="text-right font-mono">
                    {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.charges?.value ??
                      (activeInvoice.currency === 'USD' ? row.value_usd : row.value_usd * activeInvoice.exchange_rate),
                      activeInvoice.currency === 'USD' ? 2 : 0) }}
                    <span v-if="shouldShowValasBadge(row)" class="pointer valas-badge"
                      :title="`Valas Details:\n${row.cur_amount}`">
                      Valas
                    </span>
                  </td>

                  <!-- Dynamic Non VAT Charge Values -->
                  <template v-for="col in noVATCols" :key="'val-novat-' + col + '-' + row.id">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                        {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'), activeInvoice.currency) }}
                      </td>
                      <td class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                        {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'), activeInvoice.currency) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                      <div v-if="shouldShowInsuranceBadge(row, col)" class="insurance-cell-wrapper">
                        <span>{{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency)
                          }}</span>
                        <el-tag size="small" type="warning" effect="dark" class="pointer insurance-badge"
                          @click.stop="openInsuranceModal(row)">
                          Detail
                        </el-tag>
                      </div>
                      <template v-else>
                        {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency) }}
                      </template>
                    </td>
                  </template>

                  <!-- Dynamic VAT 1.1% Charge Values -->
                  <template v-for="col in vat11Cols" :key="'val-vat11-' + col + '-' + row.id">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'), activeInvoice.currency) }}
                      </td>
                      <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'), activeInvoice.currency) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                      <div v-if="shouldShowInsuranceBadge(row, col)" class="insurance-cell-wrapper">
                        <span>{{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency)
                          }}</span>
                        <el-tag size="small" type="warning" effect="dark" class="pointer insurance-badge"
                          @click.stop="openInsuranceModal(row)">
                          Detail
                        </el-tag>
                      </div>
                      <template v-else>
                        {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency) }}
                      </template>
                    </td>
                  </template>

                  <!-- Dynamic VAT 11% Charge Values -->
                  <template v-for="col in vatStandardCols" :key="'val-vatstd-' + col + '-' + row.id">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'), activeInvoice.currency) }}
                      </td>
                      <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'), activeInvoice.currency) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                      <div v-if="shouldShowInsuranceBadge(row, col)" class="insurance-cell-wrapper">
                        <span>{{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency)
                          }}</span>
                        <el-tag size="small" type="warning" effect="dark" class="pointer insurance-badge"
                          @click.stop="openInsuranceModal(row)">
                          Detail
                        </el-tag>
                      </div>
                      <template v-else>
                        {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency) }}
                      </template>
                    </td>
                  </template>

                  <!-- Total per Activity Row -->
                  <td class="text-right font-mono font-bold row-total-cell">
                    {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.total,
                      activeInvoice.currency
                        === 'USD' ? 2 : 0) }}
                  </td>
                </tr>
              </tbody>
              <tfoot>
                <!-- Row 1: SubTotal in active currency -->
                <tr class="summary-row" :class="{ 'summary-has-vat': hasAnyVAT }">
                  <td colspan="7" class="text-center font-bold">&nbsp;</td>
                  <td class="text-center font-bold">
                    {{ hasAnyVAT ? `SubTotal (${activeInvoice.currency})` : `Total (${activeInvoice.currency})` }}
                  </td>

                  <template v-for="col in noVATCols" :key="'tot-novat-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                      {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]), activeInvoice.currency
                        ===
                        'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <template v-for="col in vat11Cols" :key="'tot-vat11-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]), activeInvoice.currency
                        ===
                        'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <template v-for="col in vatStandardCols" :key="'tot-vatstd-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]), activeInvoice.currency
                        ===
                        'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <td class="text-right font-mono font-bold grand-total-cell">
                    {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcSubtotal,
                      activeInvoice.currency
                        === 'USD' ? 2 : 0) }}
                  </td>
                </tr>

                <!-- Row 2: VAT 1.1% -->
                <tr v-if="hasVAT1_1" class="calc-footer-row vat-row">
                  <td colspan="7" class="text-center font-bold">&nbsp;</td>
                  <td class="text-center font-bold text-amber-600">VAT 1.1% ({{ activeInvoice.currency }})</td>

                  <template v-for="col in noVATCols" :key="'vat11-novat-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                      <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                    </template>
                    <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-
                    </td>
                  </template>

                  <template v-for="col in vat11Cols" :key="'vat11-val-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatNumber(getColVat1_1(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold text-amber-600" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatNumber(getColVat1_1(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold text-amber-600"
                      :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColVat1_1(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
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

                  <td class="text-right font-mono font-bold text-amber-600">
                    {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcVat1_1Amount,
                      activeInvoice.currency === 'USD' ? 2 : 0) }}
                  </td>
                </tr>

                <!-- Row 3: VAT 11% -->
                <tr v-if="hasVAT11" class="calc-footer-row vat-row">
                  <td colspan="7" class="text-center font-bold">&nbsp;</td>
                  <td class="text-center font-bold text-sky-700">VAT 11% ({{ activeInvoice.currency }})</td>

                  <template v-for="col in noVATCols" :key="'vatstd-novat-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                      <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-</td>
                    </template>
                    <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-
                    </td>
                  </template>

                  <template v-for="col in vat11Cols" :key="'vatstd-vat11-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                      <td class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                    </template>
                    <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                  </template>

                  <template v-for="col in vatStandardCols" :key="'vatstd-val-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold text-sky-700"
                        :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatNumber(getColVat11(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold text-sky-700"
                        :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatNumber(getColVat11(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold text-sky-700"
                      :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getColVat11(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <td class="text-right font-mono font-bold text-sky-700">
                    {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcVat11Amount,
                      activeInvoice.currency === 'USD' ? 2 : 0) }}
                  </td>
                </tr>

                <!-- Row 4: Total (when hasAnyVAT) -->
                <tr v-if="hasAnyVAT" class="calc-footer-row total-row">
                  <td colspan="7" class="text-center font-bold">&nbsp;</td>
                  <td class="text-center font-bold text-primary">Total ({{ activeInvoice.currency }})</td>

                  <template v-for="col in noVATCols" :key="'totcol-novat-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-novat-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-novat-bg': isMixedVAT }">
                        {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold text-primary"
                      :class="{ 'vat-novat-bg': isMixedVAT }">
                      {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]), activeInvoice.currency
                        ===
                        'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <template v-for="col in vat11Cols" :key="'totcol-vat11-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatNumber(getColTotal1_1(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                        {{ formatNumber(getColTotal1_1(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold text-primary" :class="{ 'vat-11-bg': isMixedVAT }">
                      {{ formatNumber(getColTotal1_1(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <template v-for="col in vatStandardCols" :key="'totcol-vatstd-' + col">
                    <template v-if="isTripCol(col)">
                      <td class="text-right font-mono font-bold text-primary"
                        :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatNumber(getColTotal11(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                      <td class="text-right font-mono font-bold text-primary"
                        :class="{ 'vat-standard-bg': isMixedVAT }">
                        {{ formatNumber(getColTotal11(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </template>
                    <td v-else class="text-right font-mono font-bold text-primary"
                      :class="{ 'vat-standard-bg': isMixedVAT }">
                      {{ formatNumber(getColTotal11(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                    </td>
                  </template>

                  <td class="text-right font-mono font-bold text-primary">
                    {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcFinalTotal,
                      activeInvoice.currency === 'USD' ? 2 : 0) }}
                  </td>
                </tr>

                <!-- Dual Footer: Converted IDR (when currency === 'USD') -->
                <template v-if="activeInvoice.currency === 'USD'">
                  <tr class="summary-row idr-footer-row" :class="{ 'summary-has-vat': hasAnyVAT }">
                    <td colspan="7" class="text-center font-bold">&nbsp;</td>
                    <td class="text-center font-bold text-emerald-600">
                      SubTotal (IDR @ Rp {{ formatNumber(activeInvoice.exchange_rate) }})
                    </td>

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

                    <td class="text-right font-mono font-bold grand-total-cell">
                      Rp {{ formatNumber(calcSubtotalIDR, 0) }}
                    </td>
                  </tr>

                  <!-- Row 2 (IDR): VAT 1.1% -->
                  <tr v-if="hasVAT1_1" class="calc-footer-row vat-row">
                    <td colspan="7" class="text-center font-bold">&nbsp;</td>
                    <td class="text-center font-bold text-amber-600">VAT 1.1% (IDR)</td>

                    <template v-for="col in noVATCols" :key="'idr-vat11-novat-' + col">
                      <template v-if="isTripCol(col)">
                        <td class="text-center font-mono text-secondary">-</td>
                        <td class="text-center font-mono text-secondary">-</td>
                      </template>
                      <td v-else class="text-center font-mono text-secondary">-</td>
                    </template>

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

                    <td class="text-right font-mono font-bold text-amber-600">
                      Rp {{ formatNumber(calcVat1_1AmountIDR, 0) }}
                    </td>
                  </tr>

                  <!-- Row 3 (IDR): VAT 11% -->
                  <tr v-if="hasVAT11" class="calc-footer-row vat-row">
                    <td colspan="7" class="text-center font-bold">&nbsp;</td>
                    <td class="text-center font-bold text-sky-700">VAT 11% (IDR)</td>

                    <template v-for="col in noVATCols" :key="'idr-vatstd-novat-' + col">
                      <template v-if="isTripCol(col)">
                        <td class="text-center font-mono text-secondary">-</td>
                        <td class="text-center font-mono text-secondary">-</td>
                      </template>
                      <td v-else class="text-center font-mono text-secondary">-</td>
                    </template>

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

                    <td class="text-right font-mono font-bold text-sky-700">
                      Rp {{ formatNumber(calcVat11AmountIDR, 0) }}
                    </td>
                  </tr>

                  <!-- Row 4 (IDR): Total Grand Total -->
                  <tr v-if="hasAnyVAT" class="calc-footer-row total-row">
                    <td colspan="7" class="text-center font-bold">&nbsp;</td>
                    <td class="text-center font-bold text-emerald-700">Total (IDR)</td>

                    <template v-for="col in noVATCols" :key="'idr-totcol-novat-' + col">
                      <template v-if="isTripCol(col)">
                        <td class="text-right font-mono font-bold text-emerald-700">
                          {{ formatNumber(getColSubtotalIDR(col, 'Collect'), 0) }}
                        </td>
                        <td class="text-right font-mono font-bold text-emerald-700">
                          {{ formatNumber(getColSubtotalIDR(col, 'Delivery'), 0) }}
                        </td>
                      </template>
                      <td v-else class="text-right font-mono font-bold text-emerald-700">
                        {{ formatNumber(getColSubtotalIDR(col), 0) }}
                      </td>
                    </template>

                    <template v-for="col in vat11Cols" :key="'idr-totcol-vat11-' + col">
                      <template v-if="isTripCol(col)">
                        <td class="text-right font-mono font-bold text-emerald-700">
                          {{ formatNumber(getColTotal1_1IDR(col, 'Collect'), 0) }}
                        </td>
                        <td class="text-right font-mono font-bold text-emerald-700">
                          {{ formatNumber(getColTotal1_1IDR(col, 'Delivery'), 0) }}
                        </td>
                      </template>
                      <td v-else class="text-right font-mono font-bold text-emerald-700">
                        {{ formatNumber(getColTotal1_1IDR(col), 0) }}
                      </td>
                    </template>

                    <template v-for="col in vatStandardCols" :key="'idr-totcol-vatstd-' + col">
                      <template v-if="isTripCol(col)">
                        <td class="text-right font-mono font-bold text-emerald-700">
                          {{ formatNumber(getColTotal11IDR(col, 'Collect'), 0) }}
                        </td>
                        <td class="text-right font-mono font-bold text-emerald-700">
                          {{ formatNumber(getColTotal11IDR(col, 'Delivery'), 0) }}
                        </td>
                      </template>
                      <td v-else class="text-right font-mono font-bold text-emerald-700">
                        {{ formatNumber(getColTotal11IDR(col), 0) }}
                      </td>
                    </template>

                    <td class="text-right font-mono font-bold text-emerald-700">
                      Rp {{ formatNumber(calcFinalTotalIDR, 0) }}
                    </td>
                  </tr>
                </template>
              </tfoot>
            </table>
          </div>
        </div>
      </div>
    </el-drawer>

    <!-- Document View & Print Preview Modal (Quotation Document-->
    <el-dialog v-if="previewDialogMounted" v-model="previewDialogVisible" title="Invoice Document View"
      :width="isTabletOrMobile ? '96vw' : '1200px'" class="invoice-preview-dialog invoice-landscape-dialog" align-center
      append-to-body destroy-on-close @opened="handlePreviewOpened" @closed="handlePreviewClosed">
      <!-- Tablet & Mobile Zoom / Scale Controls -->
      <div v-if="isTabletOrMobile" class="doc-zoom-toolbar">
        <span class="zoom-badge">Scale: {{ Math.round(effectiveScale * 100) }}%</span>
        <el-button-group size="small">
          <el-button :disabled="effectiveScale <= 0.3" @click="zoomOut">
            <el-icon>
              <ZoomOut />
            </el-icon>
          </el-button>
          <el-button :type="manualScale === null ? 'primary' : 'default'" @click="resetToFit">
            Fit
          </el-button>
          <el-button :type="effectiveScale === 1 && manualScale === 1 ? 'primary' : 'default'" @click="zoom100">
            100%
          </el-button>
          <el-button :disabled="effectiveScale >= 1.5" @click="zoomIn">
            <el-icon>
              <ZoomIn />
            </el-icon>
          </el-button>
        </el-button-group>
      </div>

      <div ref="docViewportRef" class="document-viewport"
        :class="{ 'is-scaled': isScaled, 'is-responsive-view': isTabletOrMobile }">
        <div class="document-scale-sizer" :style="docSizerStyle">
          <div class="document-scale-wrapper" :style="docScaleWrapperStyle">
            <div v-if="activeInvoice" v-loading="previewLoading" ref="docContainerRef"
              class="document-container printable-area">
              <!-- Document Header (Brand & Reference) -->
              <div class="doc-header">
                <div class="doc-brand">
                  <BrandLogo :size="44" :adaptive="false" color="#1e3a8a" :glow="false" class="doc-logo" />
                  <div class="brand-badge-box">
                    <span class="brinks-logo-text">BRINKS</span>
                    <span class="sub-brand">Secure Logistics Worldwide.</span>
                  </div>
                </div>
                <div class="doc-title-block">
                  <h2 class="doc-title">INVOICE</h2>
                  <div class="doc-ref font-mono">{{ activeInvoice.invoice_number }}</div>
                </div>
              </div>

              <!-- Master Header Information Table -->
              <div class="doc-meta-table">
                <div class="meta-row">
                  <div class="meta-label">Invoice Number</div>
                  <div class="meta-value font-mono font-bold">{{ activeInvoice.invoice_number }}</div>
                </div>
                <div class="meta-row">
                  <div class="meta-label">Bill To</div>
                  <div class="meta-value font-bold">{{ activeInvoice.bill_to || activeInvoice.client_name }}</div>
                </div>
                <div v-if="activeInvoice.client_name && activeInvoice.bill_to !== activeInvoice.client_name"
                  class="meta-row">
                  <div class="meta-label">Client</div>
                  <div class="meta-value font-bold">{{ activeInvoice.client_name }}</div>
                </div>
                <div class="meta-row">
                  <div class="meta-label">Billing Period</div>
                  <div class="meta-value font-semibold">
                    {{ activeInvoice.period }}
                    <span v-if="activeInvoice.start_date && activeInvoice.due_date"
                      class="font-mono text-secondary text-xs" style="margin-left: 8px;">
                      ({{ formatDate(activeInvoice.start_date) }} &rarr; {{ formatDate(activeInvoice.due_date) }})
                    </span>
                  </div>
                </div>
                <div class="meta-row">
                  <div class="meta-label">Currency & Kurs</div>
                  <div class="meta-value font-mono">
                    {{ activeInvoice.currency }}
                    <span v-if="activeInvoice.exchange_rate > 1">
                      (Kurs KMK: Rp {{ formatNumber(activeInvoice.exchange_rate) }})
                    </span>
                  </div>
                </div>
                <!-- <div class="meta-row">
                  <div class="meta-label">Total Activities</div>
                  <div class="meta-value font-mono">{{ activeInvoice.details?.length || activeInvoice.total_activities
                  }}
                    Activities</div>
                </div> hid -->
              </div>

              <!-- Instructions Details inside Document View -->
              <div class="doc-items-section">
                <h3 class="section-title">Instructions Details</h3>
                <div class="doc-table-wrapper">
                  <table class="doc-print-table proforma-table"
                    :class="activeInvoice.currency === 'IDR' ? 'idr-theme' : 'usd-theme'">
                    <thead>
                      <!-- Super Headers (Mixed VAT) -->
                      <tr v-if="isMixedVAT" class="super-header-row">
                        <th colspan="8" class="th-activity-group">CARGO ACTIVITY DETAILS</th>
                        <th v-if="noVATCols.length > 0" :colspan="getVATColsColspan(noVATCols)"
                          class="th-vat-group vat-novat">
                          INVOICE (Non VAT)
                        </th>
                        <th v-if="vat11Cols.length > 0" :colspan="getVATColsColspan(vat11Cols)"
                          class="th-vat-group vat-11">
                          INVOICE (VAT 1,1%)
                        </th>
                        <th v-if="vatStandardCols.length > 0" :colspan="getVATColsColspan(vatStandardCols)"
                          class="th-vat-group vat-standard">
                          INVOICE (VAT 11%)
                        </th>
                        <th class="th-total-group">TOTAL</th>
                      </tr>

                      <!-- Column Headers -->
                      <tr class="sub-header-row">
                        <th class="col-seq" :rowspan="hasTripCol ? 2 : 1">No.</th>
                        <th class="col-inst" :rowspan="hasTripCol ? 2 : 1">Instruction No.</th>
                        <th class="col-or" :rowspan="hasTripCol ? 2 : 1">OR Numbers</th>
                        <th class="col-commodity" :rowspan="hasTripCol ? 2 : 1">Category</th>
                        <th class="col-route" :rowspan="hasTripCol ? 2 : 1">Route (From &rarr; To)</th>
                        <th class="col-dates" :rowspan="hasTripCol ? 2 : 1">Date Trip</th>
                        <th class="col-weight" :rowspan="hasTripCol ? 2 : 1">Weight (Kg)</th>
                        <th class="col-val" :rowspan="hasTripCol ? 2 : 1">Value ({{ activeInvoice.currency }})</th>

                        <!-- Dynamic Non VAT Columns -->
                        <th v-for="col in noVATCols" :key="'doc-novat-' + col" class="col-charge"
                          :class="{ 'vat-novat-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                          :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                          {{ col }}
                        </th>

                        <!-- Dynamic VAT 1.1% Columns -->
                        <th v-for="col in vat11Cols" :key="'doc-vat11-' + col" class="col-charge"
                          :class="{ 'vat-11-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                          :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                          {{ col }}
                        </th>

                        <!-- Dynamic VAT 11% Columns -->
                        <th v-for="col in vatStandardCols" :key="'doc-vatstd-' + col" class="col-charge"
                          :class="{ 'vat-standard-cell': isMixedVAT }" :colspan="isTripCol(col) ? 2 : 1"
                          :rowspan="isTripCol(col) ? 1 : (hasTripCol ? 2 : 1)">
                          {{ col }}
                        </th>

                        <!-- Row Total Column -->
                        <th class="col-row-total" :rowspan="hasTripCol ? 2 : 1">TOTAL ({{ activeInvoice.currency }})
                        </th>
                      </tr>

                      <!-- Sub-columns for per_trip charges (Collect / Delivery) -->
                      <tr v-if="hasTripCol" class="sub-header-subrow">
                        <template v-for="col in noVATCols" :key="'doc-sub-novat-' + col">
                          <template v-if="isTripCol(col)">
                            <th class="sub-col-header" :class="{ 'vat-novat-cell': isMixedVAT }">Collect</th>
                            <th class="sub-col-header" :class="{ 'vat-novat-cell': isMixedVAT }">Delivery</th>
                          </template>
                        </template>
                        <template v-for="col in vat11Cols" :key="'doc-sub-vat11-' + col">
                          <template v-if="isTripCol(col)">
                            <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Collect</th>
                            <th class="sub-col-header" :class="{ 'vat-11-cell': isMixedVAT }">Delivery</th>
                          </template>
                        </template>
                        <template v-for="col in vatStandardCols" :key="'doc-sub-vatstd-' + col">
                          <template v-if="isTripCol(col)">
                            <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Collect</th>
                            <th class="sub-col-header" :class="{ 'vat-standard-cell': isMixedVAT }">Delivery</th>
                          </template>
                        </template>
                      </tr>
                    </thead>

                    <tbody>
                      <tr v-for="(row, idx) in activeInvoice.details || []" :key="'doc-row-' + row.id" class="data-row">
                        <td class="text-center font-mono">{{ idx + 1 }}</td>
                        <td class="font-mono font-bold">{{ row.instruction_no }}</td>
                        <td class="font-mono text-xs doc-or-cell">
                          <template v-if="getOrChunks(row._orNumbers || row.or_number).length">
                            <div v-for="(chunk, cIdx) in getOrChunks(row._orNumbers || row.or_number)" :key="cIdx"
                              class="or-chunk-line">
                              {{ chunk }}
                            </div>
                          </template>
                          <span v-else>-</span>
                        </td>
                        <td class="text-center">
                          <span v-if="row.category || row.commodity" class="font-semibold">{{ row.category ||
                            row.commodity
                            }}</span>
                          <span v-else class="text-secondary">-</span>
                        </td>
                        <td>
                          <span class="route-badge">{{ row.from }} &rarr; {{ row.to }}</span>
                        </td>
                        <td class="font-mono text-xs text-secondary">
                          {{ formatDate(row.start) }} - {{ formatDate(row.due) }}
                        </td>
                        <td class="text-right font-mono">{{ formatNumber(row.chargeable_weight, 2) }}</td>
                        <td class="text-right font-mono">
                          {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(row.charges?.value ??
                            (activeInvoice.currency === 'USD' ? row.value_usd : row.value_usd *
                              activeInvoice.exchange_rate),
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                        </td>

                        <!-- Dynamic Non VAT Charge Values -->
                        <template v-for="col in noVATCols" :key="'doc-val-novat-' + col + '-' + row.id">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                              {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'),
                                activeInvoice.currency) }}
                            </td>
                            <td class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                              {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'),
                                activeInvoice.currency) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono" :class="{ 'vat-novat-bg': isMixedVAT }">
                            {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency) }}
                          </td>
                        </template>

                        <!-- Dynamic VAT 1.1% Charge Values -->
                        <template v-for="col in vat11Cols" :key="'doc-val-vat11-' + col + '-' + row.id">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'),
                                activeInvoice.currency) }}
                            </td>
                            <td class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'),
                                activeInvoice.currency) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono" :class="{ 'vat-11-bg': isMixedVAT }">
                            {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency) }}
                          </td>
                        </template>

                        <!-- Dynamic VAT 11% Charge Values -->
                        <template v-for="col in vatStandardCols" :key="'doc-val-vatstd-' + col + '-' + row.id">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Collect'),
                                activeInvoice.currency) }}
                            </td>
                            <td class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatCellCharge(getChargeTripVal(row.charges?.[col], 'Delivery'),
                                activeInvoice.currency) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono" :class="{ 'vat-standard-bg': isMixedVAT }">
                            {{ formatCellCharge(getScalarChargeVal(row.charges?.[col]), activeInvoice.currency) }}
                          </td>
                        </template>

                        <!-- Total per Activity Row -->
                        <td class="text-right font-mono font-bold row-total-cell doc-row-total-cell">
                          {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(getRowTotal(row),
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                        </td>
                      </tr>
                    </tbody>

                    <tfoot>
                      <!-- Row 1: SubTotal in active currency -->
                      <tr class="summary-row" :class="{ 'summary-has-vat': hasAnyVAT }">
                        <td colspan="7" class="text-center font-bold">&nbsp;</td>
                        <td class="text-center font-bold">
                          {{ hasAnyVAT ? `SubTotal (${activeInvoice.currency})` : `Total (${activeInvoice.currency})` }}
                        </td>

                        <template v-for="col in noVATCols" :key="'doc-tot-novat-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                            <td class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold" :class="{ 'vat-novat-bg': isMixedVAT }">
                            {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]),
                              activeInvoice.currency
                                === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <template v-for="col in vat11Cols" :key="'doc-tot-vat11-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                            <td class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold" :class="{ 'vat-11-bg': isMixedVAT }">
                            {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]),
                              activeInvoice.currency
                                === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <template v-for="col in vatStandardCols" :key="'doc-tot-vatstd-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                            <td class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold" :class="{ 'vat-standard-bg': isMixedVAT }">
                            {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]),
                              activeInvoice.currency
                                === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <td class="text-right font-mono font-bold grand-total-cell">
                          {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcSubtotal,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                        </td>
                      </tr>

                      <!-- Row 2: VAT 1.1% -->
                      <tr v-if="hasVAT1_1" class="calc-footer-row vat-row">
                        <td colspan="7" class="text-center font-bold">&nbsp;</td>
                        <td class="text-center font-bold text-amber-600">VAT 1.1% ({{ activeInvoice.currency }})</td>

                        <template v-for="col in noVATCols" :key="'doc-vat11-novat-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-
                            </td>
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-
                            </td>
                          </template>
                          <td v-else class="text-center font-mono text-secondary"
                            :class="{ 'vat-novat-bg': isMixedVAT }">-
                          </td>
                        </template>

                        <template v-for="col in vat11Cols" :key="'doc-vat11-val-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold text-amber-600"
                              :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatNumber(getColVat1_1(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                            <td class="text-right font-mono font-bold text-amber-600"
                              :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatNumber(getColVat1_1(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0)
                              }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold text-amber-600"
                            :class="{ 'vat-11-bg': isMixedVAT }">
                            {{ formatNumber(getColVat1_1(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <template v-for="col in vatStandardCols" :key="'doc-vat11-vatstd-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">
                              -</td>
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-standard-bg': isMixedVAT }">
                              -</td>
                          </template>
                          <td v-else class="text-center font-mono text-secondary"
                            :class="{ 'vat-standard-bg': isMixedVAT }">-
                          </td>
                        </template>

                        <td class="text-right font-mono font-bold text-amber-600">
                          {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcVat1_1Amount,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                        </td>
                      </tr>

                      <!-- Row 3: VAT 11% -->
                      <tr v-if="hasVAT11" class="calc-footer-row vat-row">
                        <td colspan="7" class="text-center font-bold">&nbsp;</td>
                        <td class="text-center font-bold text-sky-700">VAT 11% ({{ activeInvoice.currency }})</td>

                        <template v-for="col in noVATCols" :key="'doc-vatstd-novat-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-
                            </td>
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-novat-bg': isMixedVAT }">-
                            </td>
                          </template>
                          <td v-else class="text-center font-mono text-secondary"
                            :class="{ 'vat-novat-bg': isMixedVAT }">-
                          </td>
                        </template>

                        <template v-for="col in vat11Cols" :key="'doc-vatstd-vat11-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                            <td class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-</td>
                          </template>
                          <td v-else class="text-center font-mono text-secondary" :class="{ 'vat-11-bg': isMixedVAT }">-
                          </td>
                        </template>

                        <template v-for="col in vatStandardCols" :key="'doc-vatstd-val-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold text-sky-700"
                              :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatNumber(getColVat11(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                            <td class="text-right font-mono font-bold text-sky-700"
                              :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatNumber(getColVat11(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold text-sky-700"
                            :class="{ 'vat-standard-bg': isMixedVAT }">
                            {{ formatNumber(getColVat11(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <td class="text-right font-mono font-bold text-sky-700">
                          {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcVat11Amount,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                        </td>
                      </tr>

                      <!-- Row 4: Total (when hasAnyVAT) -->
                      <tr v-if="hasAnyVAT" class="calc-footer-row total-row">
                        <td colspan="7" class="text-center font-bold">&nbsp;</td>
                        <td class="text-center font-bold text-primary">Total ({{ activeInvoice.currency }})</td>

                        <template v-for="col in noVATCols" :key="'doc-totcol-novat-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold text-primary"
                              :class="{ 'vat-novat-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Collect'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                            <td class="text-right font-mono font-bold text-primary"
                              :class="{ 'vat-novat-bg': isMixedVAT }">
                              {{ formatNumber(getChargeTripVal(footerCharges?.column_totals?.[col], 'Delivery'),
                                activeInvoice.currency === 'USD' ? 2 : 0) }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold text-primary"
                            :class="{ 'vat-novat-bg': isMixedVAT }">
                            {{ formatNumber(getScalarChargeVal(footerCharges?.column_totals?.[col]),
                              activeInvoice.currency
                                === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <template v-for="col in vat11Cols" :key="'doc-totcol-vat11-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold text-primary"
                              :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatNumber(getColTotal1_1(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0)
                              }}
                            </td>
                            <td class="text-right font-mono font-bold text-primary"
                              :class="{ 'vat-11-bg': isMixedVAT }">
                              {{ formatNumber(getColTotal1_1(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0)
                              }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold text-primary"
                            :class="{ 'vat-11-bg': isMixedVAT }">
                            {{ formatNumber(getColTotal1_1(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <template v-for="col in vatStandardCols" :key="'doc-totcol-vatstd-' + col">
                          <template v-if="isTripCol(col)">
                            <td class="text-right font-mono font-bold text-primary"
                              :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatNumber(getColTotal11(col, 'Collect'), activeInvoice.currency === 'USD' ? 2 : 0)
                              }}
                            </td>
                            <td class="text-right font-mono font-bold text-primary"
                              :class="{ 'vat-standard-bg': isMixedVAT }">
                              {{ formatNumber(getColTotal11(col, 'Delivery'), activeInvoice.currency === 'USD' ? 2 : 0)
                              }}
                            </td>
                          </template>
                          <td v-else class="text-right font-mono font-bold text-primary"
                            :class="{ 'vat-standard-bg': isMixedVAT }">
                            {{ formatNumber(getColTotal11(col), activeInvoice.currency === 'USD' ? 2 : 0) }}
                          </td>
                        </template>

                        <td class="text-right font-mono font-bold text-primary">
                          {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(calcFinalTotal,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                        </td>
                      </tr>

                      <!-- Dual Footer: Converted IDR (when currency === 'USD') -->
                      <template v-if="activeInvoice.currency === 'USD'">
                        <tr class="summary-row idr-footer-row" :class="{ 'summary-has-vat': hasAnyVAT }">
                          <td colspan="7" class="text-center font-bold">&nbsp;</td>
                          <td class="text-center font-bold text-emerald-600">
                            SubTotal (IDR @ Rp {{ formatNumber(activeInvoice.exchange_rate) }})
                          </td>

                          <template v-for="col in noVATCols" :key="'doc-idr-tot-novat-' + col">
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

                          <template v-for="col in vat11Cols" :key="'doc-idr-tot-vat11-' + col">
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

                          <template v-for="col in vatStandardCols" :key="'doc-idr-tot-vatstd-' + col">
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

                          <td class="text-right font-mono font-bold grand-total-cell">
                            Rp {{ formatNumber(calcSubtotalIDR, 0) }}
                          </td>
                        </tr>

                        <!-- Row 2 (IDR): VAT 1.1% -->
                        <tr v-if="hasVAT1_1" class="calc-footer-row vat-row">
                          <td colspan="7" class="text-center font-bold">&nbsp;</td>
                          <td class="text-center font-bold text-amber-600">VAT 1.1% (IDR)</td>

                          <template v-for="col in noVATCols" :key="'doc-idr-vat11-novat-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-center font-mono text-secondary">-</td>
                              <td class="text-center font-mono text-secondary">-</td>
                            </template>
                            <td v-else class="text-center font-mono text-secondary">-</td>
                          </template>

                          <template v-for="col in vat11Cols" :key="'doc-idr-vat11-val-' + col">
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

                          <template v-for="col in vatStandardCols" :key="'doc-idr-vat11-vatstd-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-center font-mono text-secondary">-</td>
                              <td class="text-center font-mono text-secondary">-</td>
                            </template>
                            <td v-else class="text-center font-mono text-secondary">-</td>
                          </template>

                          <td class="text-right font-mono font-bold text-amber-600">
                            Rp {{ formatNumber(calcVat1_1AmountIDR, 0) }}
                          </td>
                        </tr>

                        <!-- Row 3 (IDR): VAT 11% -->
                        <tr v-if="hasVAT11" class="calc-footer-row vat-row">
                          <td colspan="7" class="text-center font-bold">&nbsp;</td>
                          <td class="text-center font-bold text-sky-700">VAT 11% (IDR)</td>

                          <template v-for="col in noVATCols" :key="'doc-idr-vatstd-novat-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-center font-mono text-secondary">-</td>
                              <td class="text-center font-mono text-secondary">-</td>
                            </template>
                            <td v-else class="text-center font-mono text-secondary">-</td>
                          </template>

                          <template v-for="col in vat11Cols" :key="'doc-idr-vatstd-vat11-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-center font-mono text-secondary">-</td>
                              <td class="text-center font-mono text-secondary">-</td>
                            </template>
                            <td v-else class="text-center font-mono text-secondary">-</td>
                          </template>

                          <template v-for="col in vatStandardCols" :key="'doc-idr-vatstd-val-' + col">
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

                          <td class="text-right font-mono font-bold text-sky-700">
                            Rp {{ formatNumber(calcVat11AmountIDR, 0) }}
                          </td>
                        </tr>

                        <!-- Row 4 (IDR): Total Grand Total -->
                        <tr v-if="hasAnyVAT" class="calc-footer-row total-row">
                          <td colspan="7" class="text-center font-bold">&nbsp;</td>
                          <td class="text-center font-bold text-emerald-700">Total (IDR)</td>

                          <template v-for="col in noVATCols" :key="'doc-idr-totcol-novat-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-right font-mono font-bold text-emerald-700">
                                {{ formatNumber(getColSubtotalIDR(col, 'Collect'), 0) }}
                              </td>
                              <td class="text-right font-mono font-bold text-emerald-700">
                                {{ formatNumber(getColSubtotalIDR(col, 'Delivery'), 0) }}
                              </td>
                            </template>
                            <td v-else class="text-right font-mono font-bold text-emerald-700">
                              {{ formatNumber(getColSubtotalIDR(col), 0) }}
                            </td>
                          </template>

                          <template v-for="col in vat11Cols" :key="'doc-idr-totcol-vat11-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-right font-mono font-bold text-emerald-700">
                                {{ formatNumber(getColTotal1_1IDR(col, 'Collect'), 0) }}
                              </td>
                              <td class="text-right font-mono font-bold text-emerald-700">
                                {{ formatNumber(getColTotal1_1IDR(col, 'Delivery'), 0) }}
                              </td>
                            </template>
                            <td v-else class="text-right font-mono font-bold text-emerald-700">
                              {{ formatNumber(getColTotal1_1IDR(col), 0) }}
                            </td>
                          </template>

                          <template v-for="col in vatStandardCols" :key="'doc-idr-totcol-vatstd-' + col">
                            <template v-if="isTripCol(col)">
                              <td class="text-right font-mono font-bold text-emerald-700">
                                {{ formatNumber(getColTotal11IDR(col, 'Collect'), 0) }}
                              </td>
                              <td class="text-right font-mono font-bold text-emerald-700">
                                {{ formatNumber(getColTotal11IDR(col, 'Delivery'), 0) }}
                              </td>
                            </template>
                            <td v-else class="text-right font-mono font-bold text-emerald-700">
                              {{ formatNumber(getColTotal11IDR(col), 0) }}
                            </td>
                          </template>

                          <td class="text-right font-mono font-bold text-emerald-700">
                            Rp {{ formatNumber(calcFinalTotalIDR, 0) }}
                          </td>
                        </tr>
                      </template>
                    </tfoot>
                  </table>
                </div>
              </div>

              <!-- Financial Summary / Total Breakdown Box -->
              <div class="doc-summary-box">
                <table class="doc-summary-table">
                  <tbody>
                    <tr v-if="activeInvoice.subtotal_no_vat > 0">
                      <td class="summary-label">Subtotal (Non VAT):</td>
                      <td class="summary-val font-mono">
                        {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{
                          formatNumber(activeInvoice.subtotal_no_vat,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </tr>
                    <tr v-if="activeInvoice.subtotal_vat_1_1 > 0">
                      <td class="summary-label">Subtotal (VAT 1.1% Base):</td>
                      <td class="summary-val font-mono">
                        {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{
                          formatNumber(activeInvoice.subtotal_vat_1_1,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </tr>
                    <tr v-if="activeInvoice.subtotal_vat_11 > 0">
                      <td class="summary-label">Subtotal (VAT 11% Base):</td>
                      <td class="summary-val font-mono">
                        {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{
                          formatNumber(activeInvoice.subtotal_vat_11,
                            activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </tr>
                    <tr v-if="activeInvoice.total_vat > 0">
                      <td class="summary-label">Total VAT:</td>
                      <td class="summary-val font-mono font-bold text-amber-600">
                        {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.total_vat,
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </tr>
                    <tr class="summary-total-row">
                      <td class="summary-label">Grand Total:</td>
                      <td class="summary-val font-mono font-bold">
                        {{ activeInvoice.currency === 'USD' ? '$' : 'Rp ' }}{{ formatNumber(activeInvoice.grand_total,
                          activeInvoice.currency === 'USD' ? 2 : 0) }}
                      </td>
                    </tr>
                    <tr v-if="activeInvoice.currency === 'USD' && activeInvoice.grand_total_idr"
                      class="summary-idr-row">
                      <td class="summary-label">Grand Total (IDR):</td>
                      <td class="summary-val font-mono font-bold text-emerald-700">
                        Rp {{ formatNumber(activeInvoice.grand_total_idr, 0) }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>

              <!-- Signatures Section -->
              <div class="doc-signatures">
                <div class="sig-block">
                  <div class="sig-title">Prepared By</div>
                  <div class="sig-space" />
                  <div class="sig-line">System Administrator</div>
                </div>
                <div class="sig-block">
                  <div class="sig-title">Approved By</div>
                  <div class="sig-space" />
                  <div class="sig-line">Finance / Accounting</div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <template #footer>
        <div style="display: flex; justify-content: flex-end; gap: 10px;">
          <el-button @click="previewDialogVisible = false">Close</el-button>
          <el-button type="primary" @click="handlePrint">
            <el-icon>
              <Printer />
            </el-icon>
            Print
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
          &bull; Currency: <strong class="font-mono">{{ activeInvoice?.currency }}</strong>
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
              <td class="text-center font-mono font-bold">{{ (ins.insurance_rate * 100).toFixed(2) }}%</td>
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
import { ref, reactive, computed, nextTick, onMounted, onUnmounted } from 'vue'
import BrandLogo from '@/components/BrandLogo.vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Tickets,
  Search,
  Refresh,
  OfficeBuilding,
  Calendar,
  View,
  Delete,
  Document,
  Printer,
  ZoomIn,
  ZoomOut,
  Coin,
  Money,
} from '@element-plus/icons-vue'
import { invoiceService } from '@/services/invoice.service'
import { usePermissions } from '@/composables/usePermissions'
import { useResponsive } from '@/composables/useResponsive'
import { mulRound, mulCeil, addRound } from '@/utils/decimal'
import { useOnline } from '@vueuse/core'
import type { Invoice, InvoiceDetail, InvoiceFilter, InvoiceFooterCharges } from '@/types/invoice'

const { canDeleteInvoice } = usePermissions()
const { isTabletOrMobile } = useResponsive()
const isOnline = useOnline()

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

// Drawer State
const detailDrawerVisible = ref(false)
const detailLoading = ref(false)
const activeInvoice = ref<(Invoice & { details?: (InvoiceDetail & { _orNumbers?: string[] })[] }) | null>(null)

// Document Preview & Print State
const previewDialogMounted = ref(false)
const previewDialogVisible = ref(false)
const previewLoading = ref(false)
const docViewportRef = ref<HTMLElement | null>(null)
const docContainerRef = ref<HTMLElement | null>(null)

const BASE_DOC_WIDTH = 1120
const autoScale = ref(1)
const manualScale = ref<number | null>(null)
const docHeight = ref(0)
let docResizeObserver: ResizeObserver | null = null

// Modals: OR Numbers and Insurance Details
const orModalVisible = ref(false)
const activeOrRow = ref<(InvoiceDetail & { _orNumbers?: string[] }) | null>(null)
const insuranceModalVisible = ref(false)
const activeInsuranceRow = ref<InvoiceDetail | null>(null)

// Columns & VAT category computed properties
const footerCharges = computed<InvoiceFooterCharges | null>(() => {
  if (!activeInvoice.value || !activeInvoice.value.charges) return null
  return activeInvoice.value.charges as InvoiceFooterCharges
})

const noVATCols = computed<string[]>(() => {
  return footerCharges.value?.no_vat_columns || []
})

const vat11Cols = computed<string[]>(() => {
  return footerCharges.value?.vat_1_1_columns || []
})

const vatStandardCols = computed<string[]>(() => {
  return footerCharges.value?.vat_11_columns || []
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

function isTripCol(colName: string): boolean {
  if (!footerCharges.value?.charge_columns) return false
  const found = footerCharges.value.charge_columns.find((c) => c.charge_name === colName)
  return Boolean(found?.charge_matrix === 'per_trip' || (found?.sub_columns && found.sub_columns.length > 0))
}

const hasTripCol = computed(() => {
  if (!footerCharges.value?.charge_columns) return false
  return footerCharges.value.charge_columns.some(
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

function isBankNotes(row: any): boolean {
  if (!row) return false
  const cat = (row.category || row.commodity || '').toLowerCase().trim()
  if (cat.includes('bank note') || cat.includes('banknote') || cat.includes('valas')) return true
  if (!cat && typeof row.cur_amount === 'string' && row.cur_amount.trim().length > 0) return true
  return false
}

function shouldShowInsuranceBadge(row: any, col: string): boolean {
  if (!isInsuranceCol(col)) return false
  if (!isBankNotes(row)) return false
  if (!row.insurance_details || !Array.isArray(row.insurance_details) || row.insurance_details.length === 0) return false

  const chargeVal = getScalarChargeVal(row.charges?.[col])
  if (!chargeVal || chargeVal <= 0) return false

  return true
}

function shouldShowValasBadge(row: any): boolean {
  if (!row.cur_amount) return false
  if (!isBankNotes(row)) return false

  const isUsdMode = activeInvoice.value?.currency === 'USD'
  if (!isUsdMode) {
    return true
  }

  // When view_mode is USD, only display valas badge/details if insurance is involved
  const rowHasInsurance =
    (Array.isArray(row.insurance_details) && row.insurance_details.length > 0) ||
    Object.keys(row.charges || {}).some(
      (k) => isInsuranceCol(k) && Number(getScalarChargeVal(row.charges[k])) > 0
    )

  const invoiceHasInsurance = [
    ...(noVATCols.value || []),
    ...(vat11Cols.value || []),
    ...(vatStandardCols.value || []),
    ...(footerCharges.value?.charge_columns?.map((c) => c.charge_name) || []),
  ].some((c) => isInsuranceCol(c))

  if (!rowHasInsurance && !invoiceHasInsurance) {
    return false
  }

  return true
}

function getColVat1_1(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!activeInvoice.value) return 0
  const rawVal = footerCharges.value?.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  if (activeInvoice.value.currency === 'USD') {
    return Math.round(colVal * 0.011 * 100) / 100
  }
  return Math.ceil(colVal * 0.011)
}

function getColTotal1_1(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!activeInvoice.value) return 0
  const rawVal = footerCharges.value?.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  const vat = getColVat1_1(col, subCol)
  if (activeInvoice.value.currency === 'USD') {
    return Math.round((colVal + vat) * 100) / 100
  }
  return colVal + vat
}

function getColVat11(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!activeInvoice.value) return 0
  const rawVal = footerCharges.value?.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  if (activeInvoice.value.currency === 'USD') {
    return Math.round(colVal * 0.11 * 100) / 100
  }
  return Math.ceil(colVal * 0.11)
}

function getColTotal11(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!activeInvoice.value) return 0
  const rawVal = footerCharges.value?.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  const vat = getColVat11(col, subCol)
  if (activeInvoice.value.currency === 'USD') {
    return Math.round((colVal + vat) * 100) / 100
  }
  return colVal + vat
}

const calcSubtotal = computed(() => {
  if (!activeInvoice.value) return 0
  if (footerCharges.value?.subtotal !== undefined) {
    return footerCharges.value.subtotal
  }
  return activeInvoice.value.subtotal_no_vat + activeInvoice.value.subtotal_vat_1_1 + activeInvoice.value.subtotal_vat_11
})

const calcVat1_1Amount = computed(() => {
  if (!activeInvoice.value || !hasVAT1_1.value) return 0
  if (footerCharges.value?.vat_1_1_amount !== undefined) {
    return footerCharges.value.vat_1_1_amount
  }
  const base1_1 = footerCharges.value?.total_vat_1_1 ?? activeInvoice.value.subtotal_vat_1_1 ?? 0
  if (activeInvoice.value.currency === 'USD') {
    return mulRound(base1_1, 0.011, 2)
  }
  return mulCeil(base1_1, 0.011, 0)
})

const calcVat11Amount = computed(() => {
  if (!activeInvoice.value || !hasVAT11.value) return 0
  if (footerCharges.value?.vat_11_amount !== undefined) {
    return footerCharges.value.vat_11_amount
  }
  const base11 = footerCharges.value?.total_vat_11 ?? activeInvoice.value.subtotal_vat_11 ?? 0
  if (activeInvoice.value.currency === 'USD') {
    return mulRound(base11, 0.11, 2)
  }
  return mulCeil(base11, 0.11, 0)
})

const calcFinalTotal = computed(() => {
  if (!activeInvoice.value) return 0
  return activeInvoice.value.grand_total
})

function getColSubtotalIDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  if (!activeInvoice.value) return 0
  const rate = activeInvoice.value.exchange_rate || 0
  const rawVal = footerCharges.value?.column_totals?.[col]
  const colVal = subCol ? getChargeTripVal(rawVal, subCol) : getScalarChargeVal(rawVal)
  return Math.round(colVal * rate)
}

function getColVat1_1IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  const subIDR = getColSubtotalIDR(col, subCol)
  return Math.ceil(subIDR * 0.011)
}

function getColTotal1_1IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  return getColSubtotalIDR(col, subCol) + getColVat1_1IDR(col, subCol)
}

function getColVat11IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  const subIDR = getColSubtotalIDR(col, subCol)
  return Math.ceil(subIDR * 0.11)
}

function getColTotal11IDR(col: string, subCol?: 'Collect' | 'Delivery'): number {
  return getColSubtotalIDR(col, subCol) + getColVat11IDR(col, subCol)
}

const calcSubtotalIDR = computed(() => {
  if (!activeInvoice.value) return 0
  if (activeInvoice.value.grand_total_idr !== undefined && !hasAnyVAT.value) {
    return activeInvoice.value.grand_total_idr
  }
  if (
    footerCharges.value?.subtotal_no_vat_idr !== undefined &&
    footerCharges.value?.subtotal_vat_1_1_idr !== undefined &&
    footerCharges.value?.subtotal_vat_11_idr !== undefined
  ) {
    return addRound(
      0,
      footerCharges.value.subtotal_no_vat_idr,
      footerCharges.value.subtotal_vat_1_1_idr,
      footerCharges.value.subtotal_vat_11_idr
    )
  }
  const rate = activeInvoice.value.exchange_rate || 1
  return mulRound(calcSubtotal.value, rate, 0)
})

const calcVat1_1AmountIDR = computed(() => {
  if (!activeInvoice.value || !hasVAT1_1.value) return 0
  const rate = activeInvoice.value.exchange_rate || 0
  const sub1_1IDR =
    footerCharges.value?.subtotal_vat_1_1_idr ??
    mulRound(footerCharges.value?.total_vat_1_1 ?? activeInvoice.value.subtotal_vat_1_1 ?? 0, rate, 0)
  return mulCeil(sub1_1IDR, 0.011, 0)
})

const calcVat11AmountIDR = computed(() => {
  if (!activeInvoice.value || !hasVAT11.value) return 0
  const rate = activeInvoice.value.exchange_rate || 0
  const sub11IDR =
    footerCharges.value?.subtotal_vat_11_idr ??
    mulRound(footerCharges.value?.total_vat_11 ?? activeInvoice.value.subtotal_vat_11 ?? 0, rate, 0)
  return mulCeil(sub11IDR, 0.11, 0)
})

const calcFinalTotalIDR = computed(() => {
  if (!activeInvoice.value) return 0
  if (activeInvoice.value.grand_total_idr) {
    return activeInvoice.value.grand_total_idr
  }
  return addRound(0, calcSubtotalIDR.value, calcVat1_1AmountIDR.value, calcVat11AmountIDR.value)
})

// Zoom and Scale logic for responsive document view
const effectiveScale = computed(() => {
  if (!isTabletOrMobile.value) return 1
  return manualScale.value !== null ? manualScale.value : autoScale.value
})

const isScaled = computed(() => {
  return isTabletOrMobile.value && (effectiveScale.value < 0.99 || manualScale.value !== null)
})

function calculateDocScale() {
  if (!docViewportRef.value) return
  const clientWidth = docViewportRef.value.clientWidth
  if (clientWidth > 0 && isTabletOrMobile.value) {
    const s = Math.min(1, Math.max(0.2, clientWidth / BASE_DOC_WIDTH))
    autoScale.value = Number(s.toFixed(3))
  } else {
    autoScale.value = 1
  }
  if (docContainerRef.value) {
    docHeight.value = docContainerRef.value.offsetHeight
  }
}

function zoomIn() {
  const current = effectiveScale.value
  manualScale.value = Math.min(1.5, Number((current + 0.1).toFixed(2)))
}

function zoomOut() {
  const current = effectiveScale.value
  manualScale.value = Math.max(0.3, Number((current - 0.1).toFixed(2)))
}

function resetToFit() {
  manualScale.value = null
  calculateDocScale()
}

function zoom100() {
  manualScale.value = 1
}

function handlePreviewOpened() {
  nextTick(() => {
    manualScale.value = null
    calculateDocScale()
    observeDocResize()
  })
}

function handlePreviewClosed() {
  if (docResizeObserver) {
    docResizeObserver.disconnect()
    docResizeObserver = null
  }
  manualScale.value = null
}

function observeDocResize() {
  if (typeof ResizeObserver === 'undefined') return
  if (docResizeObserver) {
    docResizeObserver.disconnect()
  }
  docResizeObserver = new ResizeObserver(() => {
    calculateDocScale()
  })
  if (docContainerRef.value) {
    docResizeObserver.observe(docContainerRef.value)
  }
  if (docViewportRef.value) {
    docResizeObserver.observe(docViewportRef.value)
  }
}

const docSizerStyle = computed(() => {
  if (!isScaled.value) return {}
  const s = effectiveScale.value
  const w = Math.ceil(BASE_DOC_WIDTH * s)
  const h = docHeight.value > 0 ? Math.ceil(docHeight.value * s) : undefined
  return {
    width: `${w}px`,
    height: h ? `${h}px` : 'auto',
  }
})

const docScaleWrapperStyle = computed(() => {
  if (!isScaled.value) return {}
  const s = effectiveScale.value
  return {
    width: `${BASE_DOC_WIDTH}px`,
    transform: `scale(${s})`,
    transformOrigin: 'top left',
  }
})

// Fetching & Actions
async function loadInvoices() {
  loading.value = true
  try {
    const res = await invoiceService.getInvoices(filter)
    if (res.status && res.data) {
      invoices.value = (Array.isArray(res.data) ? res.data : (res.data as any).data || (res.data as any).items) || []
      totalInvoices.value = res.pagination?.total ?? (res.data as any)?.total ?? 0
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

async function fetchInvoiceFull(id: number) {
  const res = await invoiceService.getInvoiceById(id)
  if (res.status && res.data) {
    const inv = res.data
    if (inv.details) {
      for (const d of inv.details) {
        ; (d as any)._orNumbers = parseOrNumbers(d.or_number)
      }
    }
    return inv
  }
  throw new Error(res.message || 'Failed to retrieve invoice details')
}

async function viewInvoiceDetails(id: number) {
  detailDrawerVisible.value = true
  detailLoading.value = true
  activeInvoice.value = null
  try {
    const inv = await fetchInvoiceFull(id)
    activeInvoice.value = inv
  } catch (err: any) {
    ElMessage.error(err.response?.data?.message || err.message || 'Error loading invoice details')
  } finally {
    detailLoading.value = false
  }
}

async function openPrintPreview(id: number) {
  previewDialogMounted.value = true
  previewDialogVisible.value = true
  previewLoading.value = true
  try {
    if (!activeInvoice.value || activeInvoice.value.id !== id) {
      activeInvoice.value = await fetchInvoiceFull(id)
    }
  } catch (err: any) {
    ElMessage.error(err.response?.data?.message || err.message || 'Failed to load invoice document')
  } finally {
    previewLoading.value = false
  }
}

function resetPrintScroll() {
  if (docViewportRef.value) {
    docViewportRef.value.scrollTop = 0
    docViewportRef.value.scrollLeft = 0
  }
  document.querySelectorAll('.el-overlay, .el-overlay-dialog, .el-dialog, .el-dialog__body').forEach((el) => {
    el.scrollTop = 0
    el.scrollLeft = 0
  })
  window.scrollTo(0, 0)
}

function handlePrint() {
  resetPrintScroll()
  nextTick(() => {
    window.print()
  })
}

function openOrNumbersModal(row: any) {
  activeOrRow.value = row
  orModalVisible.value = true
}

function openInsuranceModal(row: any) {
  activeInsuranceRow.value = row
  insuranceModalVisible.value = true
}

function copyToClipboard(text: string) {
  if (navigator?.clipboard?.writeText) {
    navigator.clipboard.writeText(text).then(() => {
      ElMessage.success('Copied to clipboard')
    })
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
    .catch(() => { })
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

function formatCellCharge(val: number | undefined, currency = 'USD'): string {
  if (val === undefined || val === null || val === 0) return '-'
  return formatNumber(val, currency === 'USD' ? 2 : 0)
}

function parseOrNumbers(raw?: string): string[] {
  if (!raw) return []
  return raw
    .split(/[,;\n]+/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function getOrChunks(rawOrOrNumbers?: string | string[], chunkSize = 3): string[] {
  const list = Array.isArray(rawOrOrNumbers)
    ? rawOrOrNumbers
    : parseOrNumbers(rawOrOrNumbers)
  if (!list || list.length === 0) return []
  const chunks: string[] = []
  for (let i = 0; i < list.length; i += chunkSize) {
    const slice = list.slice(i, i + chunkSize)
    const isLast = i + chunkSize >= list.length
    chunks.push(slice.join(', ') + (isLast ? '' : ','))
  }
  return chunks
}

function getRowTotal(row: any): number {
  if (row?.total !== undefined && row?.total !== null && !isNaN(Number(row.total)) && Number(row.total) > 0) {
    return Number(row.total)
  }
  const noVat = Number(row?.subtotal_no_vat) || 0
  const vat11 = Number(row?.subtotal_vat_1_1) || 0
  const vatStd = Number(row?.subtotal_vat_11) || 0
  if (noVat + vat11 + vatStd > 0) {
    return noVat + vat11 + vatStd
  }
  return Number(row?.total) || 0
}

onMounted(() => {
  loadInvoices()
  window.addEventListener('beforeprint', resetPrintScroll)
})

onUnmounted(() => {
  window.removeEventListener('beforeprint', resetPrintScroll)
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

.matrix-panel {
  padding: 0;
  overflow: hidden;
  margin-top: 16px;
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

.drawer-action-bar {
  display: flex;
  justify-content: flex-end;
  margin: 12px 0 16px;
}

/* Proforma-Style Matrix Table Banner & Structure */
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

/* Matrix Table Styling matching Proforma */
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

.super-header-row th {
  font-size: 0.85rem;
  font-weight: 800;
  letter-spacing: 0.5px;
  text-align: center;
  vertical-align: middle;
}

.th-activity-group {
  background-color: #f1f5f9;
  color: #334155;
  text-align: center;
}

.th-vat-group {
  text-align: center;
}

.vat-novat {
  background-color: #e0f2fe !important;
  color: #0369a1 !important;
  font-weight: 900;
  border-color: #7dd3fc !important;
  text-align: center;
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

.vat-11 {
  background-color: #ffff00 !important;
  color: #000000 !important;
  font-weight: 900;
  border-color: #ca8a04 !important;
  text-align: center;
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

.vat-standard {
  background-color: #d1d5db !important;
  color: #111827 !important;
  font-weight: 900;
  border-color: #9ca3af !important;
  text-align: center;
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
  vertical-align: middle;
}

.sub-header-row th {
  background-color: #f8fafc;
  color: #1e293b;
  font-weight: 700;
  text-align: center;
  vertical-align: middle;
}

.sub-header-subrow th {
  background-color: #f1f5f9;
  color: #334155;
  font-size: 0.78rem;
  font-weight: 700;
  text-align: center;
  vertical-align: middle;
  padding: 4px 8px;
}

.sub-col-header {
  font-size: 0.78rem;
  font-weight: 700;
  text-align: center;
  vertical-align: middle;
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

.or-more-btn {
  font-size: 10px;
  font-weight: 600;
  cursor: pointer;
  font-family: inherit;
}

.pointer {
  cursor: pointer;
}

.valas-badge {
  font-size: 11px;
  margin-left: 4px;
  background: var(--bg-box, #f1f5f9);
  padding: 1px 4px;
  border-radius: 4px;
  border: 1px solid var(--border-color, #cbd5e1);
}

.or-tag {
  background-color: #f1f5f9;
  color: #334155;
  border: 1px solid #cbd5e1;
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 11px;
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

.or-modal-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 12px;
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

/* Document View & Print Styling (Quotation Document Parity) */
.document-viewport {
  width: 100%;
  display: flex;
  justify-content: center;
  background: #f3f4f6;
  padding: 16px;
  border-radius: 8px;
  box-sizing: border-box;
  overflow-x: auto;
}

.document-scale-sizer {
  display: inline-block;
  position: relative;
}

.document-scale-wrapper {
  transform-origin: top left;
}

.document-container {
  background: #ffffff;
  color: #1f2937;
  padding: 32px 36px;
  border-radius: 8px;
  border: 1px solid #e5e7eb;
  font-family: inherit;
  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.08);
  width: 1120px;
  max-width: 100%;
  box-sizing: border-box;
}

.doc-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 16px;
  border-bottom: 2px solid #1e3a8a;
  margin-bottom: 18px;
}

.doc-brand {
  display: flex;
  align-items: center;
  gap: 12px;
}

.brand-badge-box {
  display: flex;
  flex-direction: column;
}

.doc-logo {
  flex-shrink: 0;
}

.brinks-logo-text {
  font-size: 26px;
  font-weight: 900;
  letter-spacing: 2px;
  color: #1e3a8a;
}

.sub-brand {
  font-size: 11px;
  color: #6b7280;
  display: block;
}

.doc-title-block {
  text-align: right;
}

.doc-title {
  font-size: 24px;
  font-weight: 800;
  letter-spacing: 1px;
  margin: 0;
  color: #111827;
}

.doc-ref {
  font-size: 13px;
  color: #4b5563;
  margin-top: 4px;
}

.doc-meta-table {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 1px;
  background: #e5e7eb;
  border: 1px solid #d1d5db;
  border-radius: 6px;
  overflow: hidden;
  margin-bottom: 20px;
}

.meta-row {
  display: flex;
  background: #ffffff;
  border-bottom: none;
}

.meta-row:last-child {
  border-bottom: none;
}

.meta-label {
  width: 150px;
  background: #f9fafb;
  padding: 8px 12px;
  font-weight: 600;
  font-size: 12px;
  color: #374151;
  border-right: 1px solid #e5e7eb;
}

.meta-value {
  padding: 8px 12px;
  font-size: 12px;
  color: #111827;
  flex: 1;
}

.section-title {
  font-size: 15px;
  font-weight: 700;
  margin: 16px 0 10px 0;
  color: #1f2937;
}

.doc-table-wrapper {
  border: 1px solid #e5e7eb;
  border-radius: 6px;
  overflow-x: auto;
  margin-bottom: 20px;
}

.doc-print-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 11px;
}

.doc-print-table.proforma-table {
  font-size: 10.5px;
}

.doc-print-table.proforma-table th,
.doc-print-table.proforma-table td {
  padding: 6px 8px;
}

.doc-print-table.proforma-table th {
  text-align: center;
  vertical-align: middle;
}

.doc-print-table.proforma-table .sub-header-subrow th {
  padding: 4px 6px;
  font-size: 10px;
  text-align: center;
  vertical-align: middle;
}

.doc-print-table.proforma-table .calc-footer-row td,
.doc-print-table.proforma-table .summary-row td {
  padding: 6px 8px;
  font-size: 10.5px;
}

.doc-print-table th {
  background: #f3f4f6;
  padding: 8px 10px;
  text-align: center;
  border-bottom: 1px solid #e5e7eb;
  color: #374151;
  font-weight: 700;
}

.doc-print-table td {
  padding: 8px 10px;
  border-bottom: 1px solid #f3f4f6;
  color: #1f2937;
  vertical-align: top;
}

.doc-or-cell {
  vertical-align: top;
}

.or-chunk-line {
  line-height: 1.45;
}

.doc-print-table tr:last-child td {
  border-bottom: none;
}

.doc-summary-box {
  display: flex;
  justify-content: flex-end;
  margin-bottom: 28px;
}

.doc-summary-table {
  width: 380px;
  border-collapse: collapse;
  font-size: 12px;
}

.doc-summary-table td {
  padding: 6px 12px;
}

.summary-label {
  text-align: right;
  color: #4b5563;
  font-weight: 600;
}

.summary-val {
  text-align: right;
  color: #111827;
}

.summary-total-row td {
  border-top: 2px solid #111827;
  border-bottom: 2px solid #111827;
  font-size: 14px;
  font-weight: 800;
  padding-top: 8px;
  padding-bottom: 8px;
}

.summary-idr-row td {
  font-size: 13px;
  font-weight: 700;
  padding-top: 6px;
}

.doc-signatures {
  display: flex;
  justify-content: space-between;
  margin-top: 36px;
  padding: 0 40px;
}

.sig-block {
  text-align: center;
  width: 200px;
}

.sig-title {
  font-size: 12px;
  font-weight: 600;
  color: #4b5563;
}

.sig-space {
  height: 60px;
}

.sig-line {
  border-top: 1px solid #9ca3af;
  padding-top: 6px;
  font-size: 12px;
  font-weight: 700;
  color: #111827;
}

.doc-zoom-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 6px 12px;
  margin-bottom: 10px;
  background: var(--bg-card, #f8fafc);
  border: 1px solid var(--border-color, #e2e8f0);
  border-radius: 8px;
}

.zoom-badge {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary, #64748b);
  font-family: monospace;
}

/* Dark Mode Overrides for Drawer Matrix Table */
html.dark .detail-container .proforma-table th,
html.dark .detail-container .proforma-table td {
  border-color: rgba(255, 255, 255, 0.12);
}

html.dark .detail-container .th-activity-group {
  background-color: rgba(255, 255, 255, 0.06);
  color: #e2e8f0;
}

html.dark .detail-container .sub-header-row th {
  background-color: rgba(255, 255, 255, 0.04);
  color: #cbd5e1;
}

html.dark .detail-container .vat-novat {
  background-color: #0369a1 !important;
  color: #f0f9ff !important;
  border-color: #0284c7 !important;
}

html.dark .detail-container .vat-novat-cell {
  background-color: #075985 !important;
  color: #f0f9ff !important;
}

html.dark .detail-container .vat-novat-bg {
  background-color: rgba(14px, 165, 233, 0.16) !important;
  color: #bae6fd !important;
  font-weight: 700;
}

html.dark .detail-container .vat-11 {
  background-color: #eab308 !important;
  color: #000000 !important;
  border-color: #ca8a04 !important;
}

html.dark .detail-container .vat-11-cell {
  background-color: #ca8a04 !important;
  color: #ffffff !important;
}

html.dark .detail-container .vat-11-bg {
  background-color: rgba(234, 179, 8, 0.18) !important;
  color: #fde047 !important;
  font-weight: 700;
}

html.dark .detail-container .vat-standard {
  background-color: #475569 !important;
  color: #f8fafc !important;
  border-color: #64748b !important;
}

html.dark .detail-container .vat-standard-cell {
  background-color: #334155 !important;
  color: #f8fafc !important;
}

html.dark .detail-container .vat-standard-bg {
  background-color: rgba(148, 163, 184, 0.16) !important;
  color: #f1f5f9 !important;
  font-weight: 700;
}

html.dark .detail-container .th-total-group,
html.dark .detail-container .col-row-total {
  background-color: rgba(255, 255, 255, 0.08);
  color: #f8fafc;
}

html.dark .detail-container .row-total-cell {
  background-color: rgba(255, 255, 255, 0.04);
  color: #f8fafc;
}

html.dark .detail-container .summary-row td {
  background-color: rgba(15, 23, 42, 0.95);
  color: #f8fafc;
  border-top: 2px solid rgba(255, 255, 255, 0.3);
  border-bottom: 2px solid rgba(255, 255, 255, 0.3);
}

html.dark .detail-container .summary-row.summary-has-vat td {
  border-bottom: 1px solid rgba(255, 255, 255, 0.15);
}

html.dark .detail-container .calc-footer-row td {
  background-color: rgba(15, 23, 42, 0.85);
  color: #cbd5e1;
  border-color: rgba(255, 255, 255, 0.12);
}

html.dark .detail-container .vat-row td {
  color: #f59e0b;
}

html.dark .detail-container .total-row td {
  background-color: rgba(15, 23, 42, 0.95);
  border-top: 2px solid rgba(255, 255, 255, 0.4);
  border-bottom: 3px double rgba(255, 255, 255, 0.4);
  color: #f8fafc;
}

html.dark .detail-container .total-row td:last-child {
  background-color: rgba(234, 179, 8, 0.25) !important;
  color: #fde047 !important;
}

html.dark .detail-container .route-badge {
  background: rgba(255, 255, 255, 0.08);
  color: #e2e8f0;
}

/* Document View (Print preview) Light Paper Styling Enforcement */
.document-container .doc-print-table.proforma-table th,
.document-container .doc-print-table.proforma-table td {
  border: 1px solid #cbd5e1 !important;
  color: #1f2937 !important;
}

.document-container .doc-print-table.proforma-table th {
  text-align: center !important;
  vertical-align: middle !important;
}

.document-container .super-header-row th {
  text-align: center !important;
  vertical-align: middle !important;
}

.document-container .th-activity-group {
  background-color: #f1f5f9 !important;
  color: #334155 !important;
  text-align: center !important;
}

.document-container .th-vat-group {
  text-align: center !important;
}

.document-container .sub-header-row th {
  background-color: #f8fafc !important;
  color: #1e293b !important;
  text-align: center !important;
  vertical-align: middle !important;
}

.document-container .sub-header-subrow th {
  background-color: #f1f5f9 !important;
  color: #334155 !important;
  text-align: center !important;
  vertical-align: middle !important;
}

.document-container .th-total-group,
.document-container .col-row-total {
  background-color: #e2e8f0 !important;
  color: #0f172a !important;
  text-align: center !important;
  vertical-align: middle !important;
}

.document-container .row-total-cell,
.document-container .doc-row-total-cell {
  background-color: #f8fafc !important;
  color: #0f172a !important;
  font-weight: 700 !important;
}

.document-container .vat-novat {
  background-color: #e0f2fe !important;
  color: #0369a1 !important;
  border-color: #7dd3fc !important;
}

.document-container .vat-novat-cell {
  background-color: #e0f2fe !important;
  color: #0369a1 !important;
}

.document-container .vat-novat-bg {
  background-color: #f0f9ff !important;
  color: #0c4a6e !important;
  font-weight: 700 !important;
}

.document-container .vat-11 {
  background-color: #ffff00 !important;
  color: #000000 !important;
  border-color: #ca8a04 !important;
}

.document-container .vat-11-cell {
  background-color: #ffff00 !important;
  color: #000000 !important;
}

.document-container .vat-11-bg {
  background-color: #fffde7 !important;
  color: #854d0e !important;
  font-weight: 700 !important;
}

.document-container .vat-standard {
  background-color: #d1d5db !important;
  color: #111827 !important;
  border-color: #9ca3af !important;
}

.document-container .vat-standard-cell {
  background-color: #e5e7eb !important;
  color: #111827 !important;
}

.document-container .vat-standard-bg {
  background-color: #f3f4f6 !important;
  color: #1e293b !important;
  font-weight: 700 !important;
}

.document-container .summary-row td {
  background-color: #ffffff !important;
  color: #0f172a !important;
  border-top: 2px solid #000000 !important;
  border-bottom: 2px solid #000000 !important;
}

.document-container .summary-row.summary-has-vat td {
  border-bottom: 1px solid #cbd5e1 !important;
}

.document-container .calc-footer-row td {
  background-color: #ffffff !important;
  color: #1f2937 !important;
  border-bottom: 1px solid #e2e8f0 !important;
}

.document-container .vat-row td {
  color: #b45309 !important;
}

.document-container .total-row td {
  background-color: #f8fafc !important;
  border-top: 2px solid #000000 !important;
  border-bottom: 3px double #000000 !important;
  color: #0f172a !important;
}

html.dark .document-container .total-row td:last-child,
.document-container .total-row td:last-child {
  background-color: #fef9c3 !important;
  color: #78350f !important;
  font-weight: 800 !important;
}

html.dark .document-container .grand-total-cell,
.document-container .grand-total-cell {
  background-color: #fef9c3 !important;
  color: #78350f !important;
  font-weight: 800 !important;
}

.document-container .route-badge {
  background: #f1f5f9 !important;
  color: #334155 !important;
}

html.dark .or-tag {
  background-color: #1e293b !important;
  color: #cbd5e1 !important;
  border-color: #334155 !important;
}

html.dark .or-tags-scroll {
  background: #0f172a;
  border-color: #334155;
}

html.dark .insurance-modal-table th {
  background: #1e293b;
  border-color: #334155;
}

html.dark .insurance-modal-table td {
  border-color: #334155;
}

/* Typography & Utility classes */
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

.text-right {
  text-align: right;
}

.text-center {
  text-align: center;
}

:deep(.invoice-detail-drawer .el-drawer__body) {
  background-color: var(--bg-primary);
  color: var(--text-primary);
  padding: 16px 20px;
}

:deep(.invoice-detail-drawer .el-drawer__header) {
  margin-bottom: 0;
  padding-bottom: 16px;
  border-bottom: 1px solid var(--border-color);
  color: var(--text-primary);
}
</style>

<style>
/* Global Print Styles for Native Browser Print Preview */
@media print {
  @page {
    size: landscape;
    margin: 8mm 10mm;
  }

  html,
  body,
  body.el-popup-parent--hidden {
    height: auto !important;
    min-height: 0 !important;
    max-height: none !important;
    overflow: visible !important;
    overflow-x: visible !important;
    overflow-y: visible !important;
    background: #ffffff !important;
    color: #000000 !important;
  }

  /* Hide root app layout so only the printable dialog modal content is in document flow */
  #app {
    display: none !important;
  }

  /* Hide non-printable overlays and poppers */
  .el-overlay:not(:has(.printable-area)) {
    display: none !important;
  }

  .el-tooltip__popper,
  .el-popper {
    display: none !important;
  }

  /* Reset all modal, dialog, and scaling wrappers to normal document flow */
  .el-overlay,
  .el-overlay-dialog,
  .el-dialog,
  .invoice-preview-dialog,
  .invoice-landscape-dialog,
  .el-dialog__body,
  .document-viewport,
  .document-scale-sizer,
  .document-scale-wrapper {
    position: static !important;
    display: block !important;
    width: 100% !important;
    height: auto !important;
    min-height: 0 !important;
    max-height: none !important;
    overflow: visible !important;
    overflow-x: visible !important;
    overflow-y: visible !important;
    margin: 0 !important;
    padding: 0 !important;
    border: none !important;
    box-shadow: none !important;
    background: transparent !important;
    transform: none !important;
    inset: auto !important;
    top: auto !important;
    left: auto !important;
    float: none !important;
  }

  /* Hide interactive dialog elements */
  .el-dialog__header,
  .el-dialog__footer,
  .doc-zoom-toolbar,
  .el-overlay::before,
  .el-overlay::after {
    display: none !important;
  }

  /* Printable area: clean unscaled paper flow */
  .printable-area,
  .document-container {
    position: static !important;
    display: block !important;
    width: 100% !important;
    max-width: 100% !important;
    min-height: 0 !important;
    height: auto !important;
    margin: 0 !important;
    padding: 0 !important;
    box-shadow: none !important;
    border: none !important;
    background: #ffffff !important;
    color: #000000 !important;
    overflow: visible !important;
    transform: none !important;
  }

  .doc-header,
  .doc-meta-table {
    break-inside: avoid !important;
    page-break-inside: avoid !important;
  }

  .doc-logo,
  .doc-logo svg {
    -webkit-print-color-adjust: exact !important;
    print-color-adjust: exact !important;
  }

  .doc-table-wrapper {
    overflow: visible !important;
    border: none !important;
    width: 100% !important;
    height: auto !important;
    margin-bottom: 12px !important;
  }

  .doc-print-table.proforma-table {
    font-size: 8px !important;
    width: 100% !important;
    border-collapse: collapse !important;
    table-layout: auto !important;
  }

  .doc-print-table.proforma-table thead {
    display: table-header-group !important;
  }

  .doc-print-table.proforma-table tfoot {
    display: table-row-group !important;
  }

  .doc-print-table.proforma-table tr {
    break-inside: avoid !important;
    page-break-inside: avoid !important;
  }

  .doc-print-table.proforma-table th,
  .doc-print-table.proforma-table td {
    padding: 2.5px 3px !important;
    border: 1px solid #cbd5e1 !important;
    -webkit-print-color-adjust: exact !important;
    print-color-adjust: exact !important;
  }

  .doc-print-table.proforma-table th {
    text-align: center !important;
    vertical-align: middle !important;
  }

  .doc-summary-box,
  .doc-signatures {
    break-inside: avoid !important;
    page-break-inside: avoid !important;
  }
}
</style>
