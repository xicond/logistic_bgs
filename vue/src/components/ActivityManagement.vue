<template>
  <div class="activity-management">
    <!-- Filter Panel -->
    <div class="glass-panel filter-panel">
      <div class="filter-grid">
        <div class="filter-item">
          <label class="filter-label">Client</label>
          <el-input v-model="filter.client" placeholder="Filter by client..." clearable tabindex="1"
            @clear="handleSearch" @keyup.enter="handleSearch">
            <template #prefix>
              <el-icon>
                <Search />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">Instruction No.</label>
          <el-input v-model="filter.instruction_no" placeholder="Instruction No..." clearable tabindex="2"
            @clear="handleSearch" @keyup.enter="handleSearch">
            <template #prefix>
              <el-icon>
                <Document />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">OR Number</label>
          <el-input v-model="filter.or_number" placeholder="OR Number..." clearable tabindex="3" @clear="handleSearch"
            @keyup.enter="handleSearch">
            <template #prefix>
              <el-icon>
                <Tickets />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">From</label>
          <el-input v-model="filter.from" placeholder="Origin location..." clearable tabindex="4" @clear="handleSearch"
            @keyup.enter="handleSearch">
            <template #prefix>
              <el-icon>
                <LocationInformation />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item">
          <label class="filter-label">To</label>
          <el-input v-model="filter.to" placeholder="Destination..." clearable tabindex="5" @clear="handleSearch"
            @keyup.enter="handleSearch">
            <template #prefix>
              <el-icon>
                <Location />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-item filter-item-daterange">
          <label class="filter-label">Date Range (Start & Due)</label>
          <el-date-picker v-model="dateRange" type="daterange" range-separator="to" start-placeholder="Start date"
            end-placeholder="Due date" value-format="YYYY-MM-DD" format="YYYY-MM-DD"
            :shortcuts="isMobile ? [] : dateShortcuts" :unlink-panels="true" :single-panel="isMobile"
            style="width: 100%" tabindex="6" @change="handleDateRangeChange" />
        </div>

        <div class="filter-actions">
          <el-button type="primary" plain tabindex="8" @click="handleSearch">
            <el-icon>
              <Filter />
            </el-icon> Filter
          </el-button>
          <el-button plain tabindex="9" @click="resetFilter">
            <el-icon>
              <Refresh />
            </el-icon> Reset
          </el-button>
        </div>
      </div>

      <!-- Action Toolbar -->
      <div class="action-toolbar">
        <el-button v-if="canCreate('activity')" type="success" class="import-btn" :disabled="!isOnline"
          @click="openImportDialog">
          <el-icon>
            <Upload />
          </el-icon> Import Excel
        </el-button>

        <el-button v-if="canCreate('activity')" type="primary" class="add-btn" :disabled="!isOnline"
          @click="openCreateDialog">
          <el-icon>
            <Plus />
          </el-icon>&nbsp;New Activity
        </el-button>
      </div>
    </div>

    <!-- Data Table Panel -->
    <div class="glass-panel table-panel">
      <el-table v-loading="loading" :data="activities" style="width: 100%"
        :default-sort="{ prop: 'start_date', order: 'ascending' }" @sort-change="handleSortChange"
        empty-text="No cargo activities found matching criteria" class="custom-table">
        <el-table-column v-if="!isMobile" type="index" :index="(i: number) => (filter.page - 1) * filter.limit + i + 1"
          label="No." width="60" align="center" />

        <el-table-column prop="instruction_no" label="Instruction No." width="170">
          <template #default="{ row }">
            <div class="code-badge">
              <span class="font-mono font-bold">{{ row.instruction_no }}</span>
              <el-tag v-if="row.category" size="small" type="info" effect="plain" class="cat-pill">
                {{ row.category }}
              </el-tag>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="client" label="Client" min-width="210">
          <template #default="{ row }">
            <div class="client-cell">
              <span class="client-name">{{ row.client }}</span>
              <div class="client-tags">
                <el-tag v-if="row.quotation_client_id && row.quotation_client_detail" size="small" type="success"
                  effect="light" round>
                  <el-icon>
                    <Check />
                  </el-icon> Client Linked
                </el-tag>
                <el-tag v-else size="small" type="warning" effect="light" round>
                  Unlinked Client
                </el-tag>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="or_number" label="OR Number" width="180" show-overflow-tooltip>
          <template #default="{ row }">
            <span class="font-mono text-secondary">{{ row.or_number || '-' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="Route & Address" min-width="220">
          <template #default="{ row }">
            <div class="route-cell">
              <div class="route-badge">
                <span class="loc origin">{{ row.from || '-' }}</span>
                <el-icon class="arrow-icon">
                  <Right />
                </el-icon>
                <span class="loc dest">{{ row.to || '-' }}</span>
                <span v-if="row.from_post_code && row.to_post_code" class="text-xs text-muted font-mono ml-1">({{
                  row.from_post_code || '-' }} → {{ row.to_post_code || '-' }})</span>
              </div>
              <div v-if="row.from_address || row.to_address" class="route-address-details">
                <el-tooltip v-if="row.from_address" :content="'Origin: ' + row.from_address" placement="top">
                  <div class="address-snippet">
                    <span class="addr-label">From:</span>
                    <span class="addr-val">{{ row.from_address }}</span>
                  </div>
                </el-tooltip>
                <el-tooltip v-if="row.to_address" :content="'Destination: ' + row.to_address" placement="bottom">
                  <div class="address-snippet">
                    <span class="addr-label">To:</span>
                    <span class="addr-val">{{ row.to_address }}</span>
                  </div>
                </el-tooltip>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="start_date" label="Dates" width="170" sortable="custom">
          <template #default="{ row }">
            <div class="date-stacked">
              <div class="date-row">
                <span class="date-label">Start:</span>
                <span class="date-val">{{ formatDate(row.start) }}</span>
              </div>
              <div class="date-row">
                <span class="date-label">Due:</span>
                <span class="date-val">{{ formatDate(row.due) }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="Shipment / Method" width="160">
          <template #default="{ row }">
            <div class="method-cell">
              <el-tag size="small" :type="row.shipment === 'Import' ? 'warning' : 'primary'" effect="dark" round>
                {{ row.shipment || 'Cargo' }}
              </el-tag>
              <span class="sub-text">{{ row.method || '-' }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="Weight / Value" width="170" align="right">
          <template #default="{ row }">
            <div class="weight-cell">
              <span class="gross-weight">{{ row.weight_gross || 0 }} {{ row.uom || 'Kg' }}</span>
              <span v-if="row.value_usd" class="usd-val font-mono">
                ${{ Number(row.value_usd).toLocaleString() }}
              </span>
              <el-tooltip v-if="row.cur_amount" placement="top" raw-content>
                <template #content>
                  <pre class="font-mono text-xs m-0"
                    style="margin: 0; font-family: monospace;">{{ row.cur_amount }}</pre>
                </template>
                <el-tag size="small" type="info" effect="plain" class="cur-tag pointer"
                  style="cursor: pointer; margin-top: 2px;">
                  Cur Val
                </el-tag>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="Actions" width="160" align="center" :fixed="isDesktop ? 'right' : false">
          <template #default="{ row }">
            <div class="action-buttons">
              <el-button type="info" link size="small" @click="viewDetails(row)">
                <el-icon>
                  <View />
                </el-icon>
              </el-button>
              <el-button v-if="canUpdate('activity')" type="primary" link size="small" @click="openEditDialog(row)">
                <el-icon>
                  <Edit />
                </el-icon>
              </el-button>
              <el-button v-if="canDelete('activity')" type="danger" link size="small" :disabled="!isOnline"
                @click="handleDelete(row)">
                <el-icon>
                  <Delete />
                </el-icon>
              </el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination -->
      <div class="pagination-container">
        <span class="total-text">Showing {{ activities.length }} of {{ total }} activities</span>
        <el-pagination v-model:current-page="filter.page" v-model:page-size="filter.limit" :total="total"
          :page-sizes="[10, 20, 50]" :layout="paginationLayout" :small="!isDesktop" :pager-count="isDesktop ? 7 : 5"
          background @size-change="handleSizeChange" @current-change="handleCurrentChange" />
      </div>
    </div>

    <!-- Excel Import Modal -->
    <el-dialog v-model="importDialogVisible" title="Import Cargo Activities from Excel" width="650px" destroy-on-close
      class="custom-dialog" @closed="handleImportDialogClosed">
      <div class="import-dialog-body">
        <p class="import-hint">
          Upload Excel workbook (<code>.xlsx</code> or <code>.xls</code>) adhering to the Cargo Monthly Activity
          Operational Report format. You can upload up to <strong>3 Excel files</strong> at once (max 20MB per file).
          Client names will be automatically matched to existing registered clients.
          Rows with unmatched clients will still be imported with null client IDs.
        </p>

        <el-upload ref="uploadRef" drag action="#" accept=".xlsx,.xls" :auto-upload="false" :multiple="true" :limit="3"
          :on-exceed="handleExcelExceed" :on-change="handleFileChange" :on-remove="handleFileRemove"
          class="upload-area">
          <el-icon class="el-icon--upload">
            <UploadFilled />
          </el-icon>
          <div class="el-upload__text">
            Drop up to 3 Excel files here or <em>click to browse</em>
          </div>
          <template #tip>
            <div class="el-upload__tip">
              Supported files: .xlsx (Excelize) and .xls (CDFV2 / BIFF8). Limit: max 3 files, 20MB per file.
            </div>
          </template>
        </el-upload>

        <!-- Import Results & Warnings -->
        <div v-if="importResult" class="import-result-summary">
          <el-alert :title="`Import Complete: ${importResult.imported_count} rows imported successfully.`"
            type="success" :closable="false" show-icon />

          <div v-if="importResult.warnings && importResult.warnings.length > 0" class="warnings-box">
            <h4 class="warning-title">
              <el-icon>
                <WarningFilled />
              </el-icon> Warnings Collected per Instruction No. ({{ importResult.warnings.length }})
            </h4>
            <el-table :data="importResult.warnings" size="small" max-height="220" class="warning-table">
              <el-table-column prop="row" label="Row" width="70" align="center" />
              <el-table-column prop="instruction_no" label="Instruction No." width="170">
                <template #default="{ row }">
                  <span class="font-mono font-bold">{{ row.instruction_no }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="warning" label="Reason / Warning Note" min-width="220" />
            </el-table>
          </div>
        </div>
      </div>

      <template #footer>
        <span class="dialog-footer">
          <el-button @click="importDialogVisible = false">Close</el-button>
          <el-button type="primary" :loading="importLoading" :disabled="selectedFiles.length === 0 || !isOnline"
            @click="executeImport">
            Start Import<span v-if="selectedFiles.length > 0">&nbsp;({{ selectedFiles.length }})</span>
          </el-button>
        </span>
      </template>
    </el-dialog>

    <!-- Create / Edit Dialog -->
    <el-dialog v-model="dialogVisible" :title="isEditing ? 'Edit Activity Record' : 'Create Cargo Activity'"
      :width="isMobile ? '95%' : '880px'" destroy-on-close class="custom-dialog" top="5vh">
      <el-form ref="formRef" :model="form" :rules="formRules" label-position="top" class="activity-form">
        <el-tabs v-model="activeFormTab" class="form-tabs" type="border-card">
          <!-- TAB 1: General & Client Identifiers -->
          <el-tab-pane label="General & Client" name="general">
            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Client / Company Name" prop="client">
                  <el-input v-model="form.client" placeholder="Enter client name (e.g. Bank CIMB Niaga, PT. Tbk)"
                    tabindex="10" />
                  <span class="field-hint">If matched with client master, name is synced and linked.</span>
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Quotation Client (Optional Link)" prop="quotation_client_id">
                  <el-select v-model="form.quotation_client_id" placeholder="Search quotation client..." clearable
                    filterable remote :remote-method="searchClients" :loading="clientsLoading" style="width: 100%"
                    tabindex="11">
                    <el-option v-for="c in clientsList" :key="c.client_id" :label="c.nama" :value="c.client_id" />
                    <template #footer>
                      <div class="select-pagination">
                        <el-button size="small" text :disabled="clientPage <= 1 || clientsLoading"
                          @click.stop="prevClientPage">
                          <el-icon>
                            <ArrowLeft />
                          </el-icon>
                        </el-button>
                        <span class="pagination-info">
                          Page {{ clientPage }} / {{ totalClientPages }} ({{ clientTotal }})
                        </span>
                        <el-button size="small" text :disabled="clientPage >= totalClientPages || clientsLoading"
                          @click.stop="nextClientPage">
                          <el-icon>
                            <ArrowRight />
                          </el-icon>
                        </el-button>
                      </div>
                    </template>
                  </el-select>
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Instruction No." prop="instruction_no">
                  <el-input v-model="form.instruction_no" placeholder="e.g. CGO01260712002" tabindex="12" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="OR Number" prop="or_number">
                  <el-input v-model="form.or_number" placeholder="e.g. 106300360827" tabindex="13" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Sub Client" prop="sub_client">
                  <el-input v-model="form.sub_client" placeholder="Sub-entity or division" tabindex="14" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Category" prop="category">
                  <el-input v-model="form.category" placeholder="e.g. Valuable Cargo, Bank Notes, Precious Metal"
                    tabindex="15" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16"
              v-if="form.category && (form.category.toLowerCase().includes('bank') || form.category.toLowerCase().includes('valas'))">
              <el-col :xs="24" :sm="24">
                <el-form-item label="Currency Breakdown (cur_amount) - Bank Notes" prop="cur_amount">
                  <el-input v-model="form.cur_amount" type="textarea" :rows="4"
                    placeholder="Enter currencies and amounts (e.g.):&#10;AUD             260,000&#10;CNY             395,000&#10;EUR              19,000&#10;JPY          12,000,000&#10;SGD             860,000&#10;THB              46,000&#10;USD             650,000"
                    class="font-mono" />
                  <div class="field-hint" style="font-size: 12px; color: var(--text-muted); margin-top: 4px;">
                    Exploded by line to lookup ExchangeRate table for dynamic insurance valuation.
                  </div>
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="8">
                <el-form-item label="Ref No." prop="ref_no">
                  <el-input v-model="form.ref_no" placeholder="Reference number" tabindex="16" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Bill To 1" prop="bill_to_1">
                  <el-input v-model="form.bill_to_1" placeholder="Primary billing entity" tabindex="17" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Bill To 2" prop="bill_to_2">
                  <el-input v-model="form.bill_to_2" placeholder="Secondary billing entity" tabindex="18" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-tab-pane>

          <!-- TAB 2: Shipment & Logistics Operations -->
          <el-tab-pane label="Shipment & Operations" name="operations">
            <el-row :gutter="16">
              <el-col :xs="24" :sm="8">
                <el-form-item label="Shipment Type" prop="shipment">
                  <el-select v-model="form.shipment" placeholder="Shipment" style="width: 100%" tabindex="20">
                    <el-option label="Domestic" value="Domestic" />
                    <el-option label="Import" value="Import" />
                    <el-option label="Export" value="Export" />
                  </el-select>
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Shipment No." prop="shipment_no">
                  <el-input v-model="form.shipment_no" placeholder="e.g. SHP-2026-081" tabindex="21" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Transport Method" prop="method">
                  <el-input v-model="form.method" placeholder="e.g. Air Cargo, Hand Carried" tabindex="22" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Cash Advance No." prop="cash_advance_no">
                  <el-input v-model="form.cash_advance_no" placeholder="e.g. CA-2026-0045" tabindex="23" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Req Form No." prop="req_form">
                  <el-input v-model="form.req_form" placeholder="e.g. RF-07-2026" tabindex="24" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="From (Origin City)" prop="from">
                  <el-input v-model="form.from" placeholder="Origin city (e.g. Jakarta)" tabindex="25" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="To (Destination City)" prop="to">
                  <el-input v-model="form.to" placeholder="Destination city (e.g. Medan)" tabindex="26" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="From Address (Full Address)" prop="from_address">
                  <el-input v-model="form.from_address" type="textarea" :rows="2"
                    placeholder="Full street address of origin..." />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="To Address (Full Address)" prop="to_address">
                  <el-input v-model="form.to_address" type="textarea" :rows="2"
                    placeholder="Full street address of destination..." />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="From Post Code" prop="from_post_code">
                  <el-input v-model="form.from_post_code" placeholder="Origin postal code (e.g. 10110)" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="To Post Code" prop="to_post_code">
                  <el-input v-model="form.to_post_code" placeholder="Destination postal code (e.g. 60111)" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Start Date" prop="start">
                  <el-date-picker v-model="form.start" type="date" placeholder="Start Date" value-format="YYYY-MM-DD"
                    format="YYYY-MM-DD" style="width: 100%" tabindex="27" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Due Date" prop="due">
                  <el-date-picker v-model="form.due" type="date" placeholder="Due Date" value-format="YYYY-MM-DD"
                    format="YYYY-MM-DD" style="width: 100%" tabindex="28" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="AWB / SMU" prop="awb_smu">
                  <el-input v-model="form.awb_smu" placeholder="e.g. 888-12100115" tabindex="29" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Vehicle Fleet Info" prop="vehicle_list">
                  <el-input v-model="form.vehicle_list" placeholder="Vehicle license plate / Fleet ID" tabindex="30" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Outgoing Branch" prop="branch_outgoing">
                  <el-input v-model="form.branch_outgoing" placeholder="Origin departure branch" tabindex="31" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Incoming Branch" prop="branch_incoming">
                  <el-input v-model="form.branch_incoming" placeholder="Destination arrival branch" tabindex="32" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Crews Outgoing" prop="crews_outgoing">
                  <el-input v-model="form.crews_outgoing" placeholder="Crew / escort personnel (outgoing)"
                    tabindex="33" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Crews Incoming" prop="crews_incoming">
                  <el-input v-model="form.crews_incoming" placeholder="Crew / escort personnel (incoming)"
                    tabindex="34" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-tab-pane>

          <!-- TAB 3: Cargo, Weight & Precious Metals -->
          <el-tab-pane label="Cargo & Precious Metals" name="cargo">
            <el-row :gutter="16">
              <el-col :xs="24" :sm="8">
                <el-form-item label="Gross Weight" prop="weight_gross">
                  <el-input-number v-model="form.weight_gross" :precision="2" :step="1" :min="0" style="width: 100%"
                    tabindex="40" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Net Weight" prop="weight_netto">
                  <el-input-number v-model="form.weight_netto" :precision="2" :step="1" :min="0" style="width: 100%"
                    tabindex="41" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="UoM" prop="uom">
                  <el-select v-model="form.uom" placeholder="Select UoM" clearable filterable style="width: 100%"
                    tabindex="42">
                    <el-option label="Kg" value="Kg" />
                    <el-option label="Gram" value="Gram" />
                  </el-select>
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Boxes / Quantity" prop="box">
                  <el-input-number v-model="form.box" :precision="0" :step="1" :min="0" style="width: 100%"
                    tabindex="43" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Value in USD" prop="value_usd">
                  <el-input-number v-model="form.value_usd" :precision="2" :step="1000" :min="0" style="width: 100%"
                    tabindex="44" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="24">
                <el-form-item label="Currency Amount Breakdown (cur_amount)" prop="cur_amount">
                  <el-input v-model="form.cur_amount" type="textarea" :rows="5"
                    placeholder="Enter currency breakdown (one per line):&#10;AUD             XXXX,000&#10;CNY             XXX,000&#10;EUR              XXX,000&#10;JPY          XXX,XXX,000&#10;SGD             XXX,000&#10;THB              XX,000&#10;USD             XXX,000"
                    tabindex="45" class="font-mono text-pre" />
                  <div class="field-hint" style="font-size: 12px; color: var(--text-muted); margin-top: 4px;">
                    Format: [CURRENCY_CODE] [AMOUNT] per line. Used for Bank Notes insurance calculation via
                    ExchangeRate
                    lookup.
                  </div>
                </el-form-item>
              </el-col>
            </el-row>

            <el-divider content-position="left">Precious Metals Valuation</el-divider>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="8">
                <el-form-item label="Metal Type" prop="metal_type">
                  <el-input v-model="form.metal_type" placeholder="e.g. Gold, Silver, Platinum" tabindex="46" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Troy Ounce" prop="troy_ounce">
                  <el-input v-model="form.troy_ounce" placeholder="e.g. 500.25 oz" tabindex="47" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="8">
                <el-form-item label="Metal Currency" prop="metal_cur">
                  <el-input v-model="form.metal_cur" placeholder="USD, IDR, etc." tabindex="48" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Metal Price" prop="metal_price">
                  <el-input v-model="form.metal_price" placeholder="Price per oz or unit" tabindex="49" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Metal Value (IDR)" prop="metal_value_idr">
                  <el-input v-model="form.metal_value_idr" placeholder="Total metal value in IDR" tabindex="50" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-tab-pane>

          <!-- TAB 4: Expenses & Costing -->
          <el-tab-pane label="Expenses & Billing" name="expenses">
            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Expenses: Ticket" prop="expenses_ticket">
                  <el-input v-model="form.expenses_ticket" placeholder="Ticket expenses" tabindex="60" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Expenses: Freight" prop="expenses_freight">
                  <el-input v-model="form.expenses_freight" placeholder="Freight / airfreight expenses" tabindex="61" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="12">
                <el-form-item label="Expenses: Others" prop="expenses_others">
                  <el-input v-model="form.expenses_others" placeholder="Other handling / fees" tabindex="62" />
                </el-form-item>
              </el-col>
              <el-col :xs="24" :sm="12">
                <el-form-item label="Expenses: Non Recovery" prop="expenses_non_recovery">
                  <el-input v-model="form.expenses_non_recovery" placeholder="Non recovery expenses" tabindex="63" />
                </el-form-item>
              </el-col>
            </el-row>

            <el-row :gutter="16">
              <el-col :xs="24" :sm="24">
                <el-form-item label="Expenses: Total" prop="expenses_total">
                  <el-input v-model="form.expenses_total" placeholder="Total expenses calculated" tabindex="64" />
                </el-form-item>
              </el-col>
            </el-row>
          </el-tab-pane>
        </el-tabs>
      </el-form>

      <template #footer>
        <span class="dialog-footer">
          <el-button @click="dialogVisible = false">Cancel</el-button>
          <el-button type="primary" :loading="submitLoading" :disabled="submitLoading || !isOnline" @click="submitForm">
            {{ isEditing ? 'Save Changes' : 'Create Activity' }}
          </el-button>
        </span>
      </template>
    </el-dialog>

    <!-- Detail Drawer -->
    <el-drawer v-model="detailDrawerVisible" title="Activity Full Breakdown" :size="isMobile ? '100%' : '560px'"
      class="custom-drawer">
      <div v-if="selectedActivity" class="detail-container">
        <!-- 1. Core Identifiers -->
        <div class="detail-section">
          <h4>Core Activity Identifiers</h4>
          <div class="kv-grid">
            <div class="kv-item"><span class="k">Instruction No:</span><span class="v font-mono font-bold">{{
              selectedActivity.instruction_no }}</span></div>
            <div class="kv-item"><span class="k">OR Number:</span><span class="v font-mono">{{
              selectedActivity.or_number ||
              '-' }}</span></div>
            <div class="kv-item"><span class="k">Client:</span><span class="v font-bold">{{ selectedActivity.client
            }}</span></div>
            <div class="kv-item"><span class="k">Sub Client:</span><span class="v">{{ selectedActivity.sub_client || '-'
            }}</span></div>
            <div class="kv-item">
              <span class="k">Quotation Client:</span>
              <span class="v">
                {{ selectedActivity.quotation_client_detail ? (selectedActivity.quotation_client_detail.bill_to_name ||
                  selectedActivity.quotation_client_detail.nama) + ' (ID #' +
                  selectedActivity.quotation_client_id + ')' : (selectedActivity.quotation_client_id ? 'ID #' +
                    selectedActivity.quotation_client_id :
                    'Not Linked') }}
              </span>
            </div>
            <div class="kv-item"><span class="k">Category:</span><span class="v">{{ selectedActivity.category || '-'
            }}</span></div>
            <div class="kv-item"><span class="k">Ref No:</span><span class="v">{{ selectedActivity.ref_no || '-'
            }}</span>
            </div>
            <div class="kv-item"><span class="k">Bill To 1:</span><span class="v">{{ selectedActivity.bill_to_1 || '-'
            }}</span></div>
            <div class="kv-item"><span class="k">Bill To 2:</span><span class="v">{{ selectedActivity.bill_to_2 || '-'
            }}</span></div>
          </div>
        </div>

        <!-- 2. Logistics & Movement -->
        <div class="detail-section">
          <h4>Logistics & Movement</h4>
          <div class="kv-grid">
            <div class="kv-item"><span class="k">Shipment:</span><span class="v">{{ selectedActivity.shipment || '-'
            }}</span></div>
            <div class="kv-item"><span class="k">Shipment No:</span><span class="v font-mono">{{
              selectedActivity.shipment_no || '-' }}</span></div>
            <div class="kv-item"><span class="k">Method:</span><span class="v">{{ selectedActivity.method || '-'
            }}</span>
            </div>
            <div class="kv-item"><span class="k">Cash Advance:</span><span class="v font-mono">{{
              selectedActivity.cash_advance_no || '-' }}</span></div>
            <div class="kv-item"><span class="k">Req Form:</span><span class="v font-mono">{{ selectedActivity.req_form
              ||
              '-' }}</span></div>
            <div class="kv-item"><span class="k">From (City):</span><span class="v">{{ selectedActivity.from || '-'
                }}</span></div>
            <div class="kv-item"><span class="k">To (City):</span><span class="v">{{ selectedActivity.to || '-'
                }}</span>
            </div>
            <div v-if="selectedActivity.from_post_code && selectedActivity.to_post_code" class="kv-item full-width">
              <span class="k">Postal Codes:</span>
              <span class="v font-mono">{{ selectedActivity.from_post_code || '-' }} → {{ selectedActivity.to_post_code
                ||
                '-' }}</span>
            </div>
            <div v-if="selectedActivity.from_address" class="kv-item full-width">
              <span class="k">From Address:</span>
              <span class="v text-muted">{{ selectedActivity.from_address }}</span>
            </div>
            <div v-if="selectedActivity.to_address" class="kv-item full-width">
              <span class="k">To Address:</span>
              <span class="v text-muted">{{ selectedActivity.to_address }}</span>
            </div>
            <div class="kv-item"><span class="k">Start Date:</span><span class="v">{{ formatDate(selectedActivity.start)
            }}</span></div>
            <div class="kv-item"><span class="k">Due Date:</span><span class="v">{{ formatDate(selectedActivity.due)
            }}</span></div>
            <div class="kv-item"><span class="k">AWB / SMU:</span><span class="v font-mono">{{ selectedActivity.awb_smu
              ||
              '-' }}</span></div>
            <div class="kv-item"><span class="k">Vehicle Fleet:</span><span class="v">{{ selectedActivity.vehicle_list
              ||
              '-' }}</span></div>
            <div class="kv-item"><span class="k">Outgoing Branch:</span><span class="v">{{
              selectedActivity.branch_outgoing
              || '-' }}</span></div>
            <div class="kv-item"><span class="k">Incoming Branch:</span><span class="v">{{
              selectedActivity.branch_incoming
              || '-' }}</span></div>
            <div class="kv-item"><span class="k">Crews (Out):</span><span class="v">{{ selectedActivity.crews_outgoing
              ||
              '-' }}</span></div>
            <div class="kv-item"><span class="k">Crews (In):</span><span class="v">{{ selectedActivity.crews_incoming ||
              '-'
                }}</span></div>
          </div>
        </div>

        <!-- 3. Cargo Weights & Valuations -->
        <div class="detail-section">
          <h4>Cargo Weights & Valuations</h4>
          <div class="kv-grid">
            <div class="kv-item"><span class="k">Gross Weight:</span><span class="v">{{ selectedActivity.weight_gross ||
              0
                }} {{ selectedActivity.uom || 'Kg' }}</span></div>
            <div class="kv-item"><span class="k">Net Weight:</span><span class="v">{{ selectedActivity.weight_netto || 0
            }}
                {{ selectedActivity.uom || 'Kg' }}</span></div>
            <div class="kv-item"><span class="k">Boxes / Qty:</span><span class="v">{{ selectedActivity.box || 0
            }}</span>
            </div>
            <div class="kv-item"><span class="k">Value (USD):</span><span class="v font-mono font-bold">${{
              Number(selectedActivity.value_usd || 0).toLocaleString() }}</span></div>
            <div class="kv-item full-width"><span class="k">Currency Amount:</span><span class="v font-mono text-pre">{{
              selectedActivity.cur_amount || '-' }}</span></div>
          </div>
        </div>

        <!-- 4. Precious Metals Valuation -->
        <div class="detail-section">
          <h4>Precious Metals Valuation</h4>
          <div class="kv-grid">
            <div class="kv-item"><span class="k">Metal Type:</span><span class="v">{{ selectedActivity.metal_type || '-'
            }}</span></div>
            <div class="kv-item"><span class="k">Troy Ounce:</span><span class="v font-bold">{{
              selectedActivity.troy_ounce
              || '-' }}</span></div>
            <div class="kv-item"><span class="k">Currency:</span><span class="v">{{ selectedActivity.metal_cur || '-'
            }}</span></div>
            <div class="kv-item"><span class="k">Unit Price:</span><span class="v">{{ selectedActivity.metal_price ||
              '-'
                }}</span></div>
            <div class="kv-item"><span class="k">Value (IDR):</span><span class="v font-bold">{{
              selectedActivity.metal_value_idr || '-' }}</span></div>
          </div>
        </div>

        <!-- 5. Operational Expenses -->
        <div class="detail-section">
          <h4>Operational Expenses</h4>
          <div class="kv-grid">
            <div class="kv-item"><span class="k">Ticket:</span><span class="v">{{ selectedActivity.expenses_ticket ||
              '-'
                }}</span></div>
            <div class="kv-item"><span class="k">Freight:</span><span class="v">{{ selectedActivity.expenses_freight ||
              '-'
                }}</span></div>
            <div class="kv-item"><span class="k">Others:</span><span class="v">{{ selectedActivity.expenses_others ||
              '-'
                }}</span></div>
            <div class="kv-item"><span class="k">Non Recovery:</span><span class="v">{{
              selectedActivity.expenses_non_recovery || '-' }}</span></div>
            <div class="kv-item full-width"><span class="k">Total Expenses:</span><span
                class="v font-bold text-accent">{{
                  selectedActivity.expenses_total || '-' }}</span></div>
          </div>
        </div>

        <!-- 6. Audit Trail -->
        <div class="detail-section">
          <h4>Audit Trail</h4>
          <div class="kv-grid">
            <div class="kv-item"><span class="k">Modified By:</span><span class="v">{{ selectedActivity.modified_by ||
              'system' }}</span></div>
            <div class="kv-item"><span class="k">Modified At:</span><span class="v">{{
              formatDate(selectedActivity.modified_at) }}</span></div>
            <div class="kv-item"><span class="k">Created At:</span><span class="v">{{
              formatDate(selectedActivity.created_at) }}</span></div>
          </div>
        </div>
      </div>
    </el-drawer>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import axios from 'axios'
import { ElMessage, ElMessageBox, ElNotification } from 'element-plus'
import type { FormInstance, FormRules, UploadFile, UploadFiles } from 'element-plus'
import {
  Search,
  Filter,
  Refresh,
  Plus,
  Edit,
  Delete,
  View,
  Upload,
  UploadFilled,
  Right,
  Check,
  Document,
  Tickets,
  Location,
  LocationInformation,
  WarningFilled,
} from '@element-plus/icons-vue'
import { activityService } from '@/services/activity.service'
import { clientService } from '@/services/client.service'
import { usePermissions } from '@/composables/usePermissions'
import { useResponsive } from '@/composables/useResponsive'
import { useQuerySync } from '@/composables/useQuerySync'
import { useOnline } from '@vueuse/core'
import type {
  Activity,
  ActivityFilter,
  ActivityUoM,
  CreateActivityDTO,
  UpdateActivityDTO,
  ActivityImportResult,
} from '@/types/activity'
import type { ClientReferenceItem } from '@/types/client'

const { canCreate, canUpdate, canDelete } = usePermissions()
const { isMobile, isDesktop } = useResponsive()
const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()
const isOnline = useOnline()

const loading = ref(false)
const submitLoading = ref(false)
const dialogVisible = ref(false)
const isEditing = ref(false)
const currentEditId = ref<number | null>(null)
const activeFormTab = ref('general')
const detailDrawerVisible = ref(false)
const selectedActivity = ref<Activity | null>(null)

// Import Excel State
const importDialogVisible = ref(false)
const importLoading = ref(false)
const selectedFiles = ref<File[]>([])
const importResult = ref<ActivityImportResult | null>(null)
const uploadRef = ref()

const activities = ref<Activity[]>([])
const clientsList = ref<ClientReferenceItem[]>([])
const clientsLoading = ref(false)
const clientPage = ref(1)
const clientTotal = ref(0)
const clientSearchText = ref('')
const totalClientPages = computed(() => Math.max(1, Math.ceil(clientTotal.value / 10)))
const total = ref(0)

const filter = reactive<ActivityFilter & { page: number; limit: number }>({
  page: getQueryNumber('page', 1) || 1,
  limit: getQueryNumber('limit', 20) || 20,
  client: getQueryString('client', ''),
  instruction_no: getQueryString('instruction_no', ''),
  or_number: getQueryString('or_number', ''),
  start: getQueryString('start', ''),
  due: getQueryString('due', ''),
  from: getQueryString('from', ''),
  to: getQueryString('to', ''),
  sort_by: getQueryString('sort_by', 'start_date'),
  sort_order: (getQueryString('sort_order', 'asc') as 'asc' | 'desc'),
})

const dateRange = ref<[string, string] | null>(
  filter.start || filter.due ? [filter.start || '', filter.due || ''] : null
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
    filter.start = val[0]
    filter.due = val[1]
  } else {
    filter.start = ''
    filter.due = ''
  }
  filter.page = 1
  syncUrl()
  fetchActivities()
}

const syncUrl = () => {
  syncQuery(
    {
      page: filter.page,
      limit: filter.limit,
      client: filter.client,
      instruction_no: filter.instruction_no,
      or_number: filter.or_number,
      start: filter.start,
      due: filter.due,
      from: filter.from,
      to: filter.to,
      sort_by: filter.sort_by,
      sort_order: filter.sort_order,
    },
    {
      page: 1,
      limit: 20,
      sort_by: 'start_date',
      sort_order: 'asc',
    }
  )
}

const formRef = ref<FormInstance>()
const form = reactive<CreateActivityDTO>({
  client_id: null,
  quotation_client_id: null,
  client: '',
  sub_client: '',
  category: '',
  bill_to_1: '',
  bill_to_2: '',
  ref_no: '',
  from: '',
  to: '',
  from_address: '',
  to_address: '',
  from_post_code: null,
  to_post_code: null,
  method: 'Air Cargo',
  shipment: 'Domestic',
  shipment_no: '',
  cash_advance_no: '',
  req_form: '',
  instruction_no: '',
  or_number: '',
  uom: 'Kg',
  crews_outgoing: '',
  crews_incoming: '',
  weight_netto: 0,
  weight_gross: 0,
  box: 0,
  cur_amount: '',
  value_usd: 0,
  metal_type: '',
  troy_ounce: '',
  metal_cur: '',
  metal_price: '',
  metal_value_idr: '',
  awb_smu: '',
  start: '',
  due: '',
  expenses_ticket: '',
  expenses_freight: '',
  expenses_others: '',
  expenses_non_recovery: '',
  expenses_total: '',
  branch_outgoing: '',
  branch_incoming: '',
  vehicle_list: '',
})

const formRules: FormRules = {
  client: [
    { required: true, message: 'Client name is required', trigger: 'blur' },
    { min: 2, message: 'Client name must be at least 2 characters', trigger: 'blur' },
  ],
  instruction_no: [
    { required: true, message: 'Instruction No. is required', trigger: 'blur' },
  ],
}

const formatDate = (dateStr?: string | null): string => {
  if (!dateStr) return '-'
  try {
    const d = new Date(dateStr)
    return isNaN(d.getTime()) ? dateStr : d.toISOString().split('T')[0]
  } catch {
    return dateStr
  }
}

let currentAbortController: AbortController | null = null
let clientsLookupAbortController: AbortController | null = null

const loadClients = async (page = 1, search = '') => {
  if (clientsLookupAbortController) {
    clientsLookupAbortController.abort()
  }
  clientsLookupAbortController = new AbortController()
  const controller = clientsLookupAbortController
  clientsLoading.value = true
  try {
    const res = await clientService.listReference({ nama: search, page, limit: 10 }, controller.signal)
    if (res.data) {
      clientsList.value = res.data
      clientPage.value = res.pagination?.page ?? page
      clientTotal.value = res.pagination?.total ?? res.data.length
      clientSearchText.value = search
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    // Ignore error in lookup preloading
  } finally {
    if (clientsLookupAbortController === controller) {
      clientsLoading.value = false
    }
  }
}

const searchClients = (query: string) => {
  loadClients(1, query)
}

const prevClientPage = () => {
  if (clientPage.value > 1) {
    loadClients(clientPage.value - 1, clientSearchText.value)
  }
}

const nextClientPage = () => {
  if (clientPage.value < totalClientPages.value) {
    loadClients(clientPage.value + 1, clientSearchText.value)
  }
}

const fetchActivities = async () => {
  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController
  loading.value = true
  try {
    const res = await activityService.list(filter, controller.signal)
    if (res.data) {
      activities.value = (Array.isArray(res.data) ? res.data : (res.data as any).data || (res.data as any).items) || []
      total.value = res.pagination?.total ?? (res.data as any)?.total ?? 0
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    const errorMsg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message || 'Failed to fetch cargo activities'
    ElMessage.error(errorMsg)
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

const handleSearch = () => {
  filter.page = 1
  syncUrl()
  fetchActivities()
}

const paginationLayout = computed(() => {
  const isSingle = total.value <= (filter.limit || 10)
  if (isSingle) {
    return isMobile.value ? '' : 'sizes'
  }
  return isMobile.value ? 'prev, pager, next' : (isDesktop.value ? 'sizes, prev, pager, next, jumper' : 'sizes, prev, pager, next')
})

const handleSizeChange = (val: number) => {
  filter.limit = val
  filter.page = 1
  syncUrl()
  fetchActivities()
}

const handleCurrentChange = (val: number) => {
  filter.page = val
  syncUrl()
  fetchActivities()
}

const handleSortChange = ({ prop, order }: { prop: string; order: string | null }) => {
  if (prop === 'start_date' || prop === 'start') {
    filter.sort_by = 'start_date'
  } else if (prop) {
    filter.sort_by = prop
  } else {
    filter.sort_by = 'start_date'
  }
  filter.sort_order = order === 'descending' ? 'desc' : 'asc'
  filter.page = 1
  syncUrl()
  fetchActivities()
}

const resetFilter = () => {
  filter.client = ''
  filter.instruction_no = ''
  filter.or_number = ''
  filter.start = ''
  filter.due = ''
  filter.from = ''
  filter.to = ''
  filter.sort_by = 'start_date'
  filter.sort_order = 'asc'
  filter.page = 1
  filter.limit = 20
  dateRange.value = null
  syncUrl()
  fetchActivities()
}

watch(
  () => [
    route.query.client,
    route.query.instruction_no,
    route.query.or_number,
    route.query.start,
    route.query.due,
    route.query.from,
    route.query.to,
    route.query.sort_by,
    route.query.sort_order,
    route.query.page,
    route.query.limit,
  ],
  () => {
    const cl = getQueryString('client', '')
    const ins = getQueryString('instruction_no', '')
    const orN = getQueryString('or_number', '')
    const st = getQueryString('start', '')
    const du = getQueryString('due', '')
    const fr = getQueryString('from', '')
    const to = getQueryString('to', '')
    const sb = getQueryString('sort_by', 'start_date')
    const so = (getQueryString('sort_order', 'asc') as 'asc' | 'desc')
    const p = getQueryNumber('page', 1) || 1
    const l = getQueryNumber('limit', 20) || 20

    if (
      filter.client !== cl ||
      filter.instruction_no !== ins ||
      filter.or_number !== orN ||
      filter.start !== st ||
      filter.due !== du ||
      filter.from !== fr ||
      filter.to !== to ||
      filter.sort_by !== sb ||
      filter.sort_order !== so ||
      filter.page !== p ||
      filter.limit !== l
    ) {
      filter.client = cl
      filter.instruction_no = ins
      filter.or_number = orN
      filter.start = st
      filter.due = du
      filter.from = fr
      filter.to = to
      filter.sort_by = sb
      filter.sort_order = so
      filter.page = p
      filter.limit = l
      dateRange.value = st || du ? [st, du] : null
      fetchActivities()
    }
  }
)

const openCreateDialog = () => {
  isEditing.value = false
  currentEditId.value = null
  activeFormTab.value = 'general'
  Object.assign(form, {
    client_id: null,
    quotation_client_id: null,
    client: '',
    sub_client: '',
    category: '',
    bill_to_1: '',
    bill_to_2: '',
    ref_no: '',
    from: '',
    to: '',
    from_address: '',
    to_address: '',
    from_post_code: null,
    to_post_code: null,
    method: 'Air Cargo',
    shipment: 'Domestic',
    shipment_no: '',
    cash_advance_no: '',
    req_form: '',
    instruction_no: '',
    or_number: '',
    uom: 'Kg',
    crews_outgoing: '',
    crews_incoming: '',
    weight_netto: 0,
    weight_gross: 0,
    box: 0,
    cur_amount: '',
    value_usd: 0,
    metal_type: '',
    troy_ounce: '',
    metal_cur: '',
    metal_price: '',
    metal_value_idr: '',
    awb_smu: '',
    start: '',
    due: '',
    expenses_ticket: '',
    expenses_freight: '',
    expenses_others: '',
    expenses_non_recovery: '',
    expenses_total: '',
    branch_outgoing: '',
    branch_incoming: '',
    vehicle_list: '',
  })
  dialogVisible.value = true
}

const openEditDialog = (row: Activity) => {
  isEditing.value = true
  currentEditId.value = row.id
  activeFormTab.value = 'general'
  Object.assign(form, {
    client_id: row.client_id || null,
    quotation_client_id: row.quotation_client_id || null,
    client: row.client || '',
    sub_client: row.sub_client || '',
    category: row.category || '',
    bill_to_1: row.bill_to_1 || '',
    bill_to_2: row.bill_to_2 || '',
    ref_no: row.ref_no || '',
    from: row.from || '',
    to: row.to || '',
    from_address: row.from_address || '',
    to_address: row.to_address || '',
    from_post_code: row.from_post_code || null,
    to_post_code: row.to_post_code || null,
    method: row.method || 'Air Cargo',
    shipment: row.shipment || 'Domestic',
    shipment_no: row.shipment_no || '',
    cash_advance_no: row.cash_advance_no || '',
    req_form: row.req_form || '',
    instruction_no: row.instruction_no || '',
    or_number: row.or_number || '',
    uom: (row.uom as ActivityUoM) || null,
    crews_outgoing: row.crews_outgoing || '',
    crews_incoming: row.crews_incoming || '',
    weight_netto: row.weight_netto || 0,
    weight_gross: row.weight_gross || 0,
    box: row.box || 0,
    cur_amount: row.cur_amount || '',
    value_usd: row.value_usd || 0,
    metal_type: row.metal_type || '',
    troy_ounce: row.troy_ounce || '',
    metal_cur: row.metal_cur || '',
    metal_price: row.metal_price || '',
    metal_value_idr: row.metal_value_idr || '',
    awb_smu: row.awb_smu || '',
    start: row.start ? formatDate(row.start) : '',
    due: row.due ? formatDate(row.due) : '',
    expenses_ticket: row.expenses_ticket || '',
    expenses_freight: row.expenses_freight || '',
    expenses_others: row.expenses_others || '',
    expenses_non_recovery: row.expenses_non_recovery || '',
    expenses_total: row.expenses_total || '',
    branch_outgoing: row.branch_outgoing || '',
    branch_incoming: row.branch_incoming || '',
    vehicle_list: row.vehicle_list || '',
  })
  dialogVisible.value = true
}

const viewDetails = (row: Activity) => {
  selectedActivity.value = row
  detailDrawerVisible.value = true
}

const submitForm = async () => {
  if (!formRef.value) return
  await formRef.value.validate(async (valid, invalidFields) => {
    if (!valid) {
      // Scroll to first invalid field (Rule 63)
      if (invalidFields) {
        const firstKey = Object.keys(invalidFields)[0]
        const element = document.querySelector(`[prop="${firstKey}"] input, [prop="${firstKey}"] select`)
        if (element) {
          (element as HTMLElement).focus()
          element.scrollIntoView({ behavior: 'smooth', block: 'center' })
        }
      }
      return
    }

    submitLoading.value = true
    try {
      if (isEditing.value && currentEditId.value) {
        await activityService.update(currentEditId.value, form as UpdateActivityDTO)
        ElMessage.success('Activity updated successfully')
      } else {
        await activityService.create(form)
        ElMessage.success('Activity created successfully')
      }
      dialogVisible.value = false
      fetchActivities()
    } catch (err: unknown) {
      const errorMsg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message || 'Operation failed'
      ElMessage.error(errorMsg)
    } finally {
      submitLoading.value = false
    }
  })
}

const handleDelete = (row: Activity) => {
  ElMessageBox.confirm(
    `Are you sure you want to delete activity "${row.instruction_no}"?`,
    'Warning',
    {
      confirmButtonText: 'Yes, Delete',
      cancelButtonText: 'Cancel',
      type: 'warning',
    }
  ).then(async () => {
    try {
      await activityService.delete(row.id)
      ElMessage.success('Activity deleted successfully')
      fetchActivities()
    } catch (err: unknown) {
      const errorMsg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message || 'Failed to delete activity'
      ElMessage.error(errorMsg)
    }
  })
}

// Import Excel Functions
const openImportDialog = () => {
  selectedFiles.value = []
  importResult.value = null
  if (uploadRef.value) {
    uploadRef.value.clearFiles()
  }
  importDialogVisible.value = true
}

const handleImportDialogClosed = () => {
  selectedFiles.value = []
  importResult.value = null
  if (uploadRef.value) {
    uploadRef.value.clearFiles()
  }
}

const handleExcelExceed = () => {
  ElMessage.warning('Maksimal 3 file Excel yang dapat diupload sekaligus')
}

const handleFileChange = (_uploadFile: UploadFile, uploadFiles: UploadFiles) => {
  if (uploadFiles.length > 3) {
    ElMessage.warning('Maksimal 3 file Excel yang dapat diupload sekaligus. Hanya 3 file pertama yang akan diproses.')
  }
  const validFiles: File[] = []
  for (const f of uploadFiles.slice(0, 3)) {
    if (f.raw) {
      if (f.raw.size > 20 * 1024 * 1024) {
        ElMessage.warning(`File '${f.raw.name}' melebihi batas maksimal 20MB`)
        continue
      }
      const ext = f.raw.name.toLowerCase().split('.').pop()
      if (ext !== 'xlsx' && ext !== 'xls') {
        ElMessage.warning(`File '${f.raw.name}' memiliki format tidak didukung (.${ext})`)
        continue
      }
      validFiles.push(f.raw)
    }
  }
  selectedFiles.value = validFiles
}

const handleFileRemove = (_uploadFile: UploadFile, uploadFiles: UploadFiles) => {
  selectedFiles.value = uploadFiles.map((f) => f.raw).filter(Boolean) as File[]
}

const executeImport = async () => {
  if (selectedFiles.value.length === 0) {
    ElMessage.warning('Silakan pilih minimal 1 file Excel (.xlsx atau .xls) untuk diimport')
    return
  }
  if (selectedFiles.value.length > 3) {
    ElMessage.warning('Maksimal 3 file Excel yang dapat diupload sekaligus')
    return
  }

  importLoading.value = true
  try {
    const res = await activityService.importExcel(selectedFiles.value)
    if (res.data) {
      importResult.value = res.data
      importDialogVisible.value = false
      selectedFiles.value = []
      if (uploadRef.value) {
        uploadRef.value.clearFiles()
      }
      fetchActivities()
      if (res.data.warnings && res.data.warnings.length > 0) {
        ElNotification({
          title: 'Import Complete with Warnings',
          message: `${res.data.imported_count} rows imported successfully across ${selectedFiles.value.length || 1} file(s), with ${res.data.warnings.length} warning(s).`,
          type: 'warning',
          duration: 6000,
        })
      } else {
        ElMessage.success(res.message || 'Import processed successfully')
      }
    }
  } catch (err: unknown) {
    let errorMsg = 'Import failed'
    if (axios.isAxiosError(err)) {
      if (err.response?.status === 413 || (typeof err.response?.data === 'string' && err.response.data.includes('Request Entity Too Large'))) {
        errorMsg = 'Gateway Error: Request Entity Too Large'
      } else if (err.response?.data?.message) {
        errorMsg = err.response.data.message
      }
    } else {
      const resp = (err as { response?: { status?: number; data?: { message?: string } | string } })?.response
      if (resp?.status === 413 || (typeof resp?.data === 'string' && resp.data.includes('Request Entity Too Large'))) {
        errorMsg = 'Gateway Error: Request Entity Too Large'
      } else if (typeof resp?.data === 'object' && resp?.data && 'message' in resp.data && resp.data.message) {
        errorMsg = resp.data.message
      }
    }
    ElMessage.error(errorMsg)
  } finally {
    importLoading.value = false
  }
}

// Immediate data fetch during Vue setup for fastest TTI
fetchActivities()

onMounted(() => {
  loadClients()
})

onUnmounted(() => {
  if (currentAbortController) currentAbortController.abort()
  if (clientsLookupAbortController) clientsLookupAbortController.abort()
})
</script>

<style scoped>
.activity-management {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.filter-panel {
  padding: 20px;
  border-radius: 14px;
}

.filter-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 14px;
  align-items: flex-end;
}

.filter-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.filter-item-daterange {
  grid-column: span 2;
  min-width: 260px;
}

@media (max-width: 768px) {
  .filter-item-daterange {
    grid-column: span 1;
    min-width: 100%;
  }
}

.filter-label {
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}

.filter-actions {
  display: flex;
  gap: 8px;
  align-items: flex-end;
}

.action-toolbar {
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--el-border-color-lighter);
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 12px;
}

.table-panel {
  padding: 16px;
  border-radius: 14px;
}

.code-badge {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.cat-pill {
  width: fit-content;
  font-size: 0.72rem;
}

.client-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.client-name {
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.client-tags {
  display: flex;
  gap: 6px;
}

.route-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.route-badge {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 0.85rem;
}

.route-address-details {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.address-snippet {
  font-size: 0.72rem;
  color: var(--el-text-color-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 220px;
  cursor: pointer;
  line-height: 1.2;
}

.address-snippet:hover {
  color: var(--el-color-primary);
}

.addr-label {
  font-weight: 600;
  color: var(--el-text-color-placeholder);
  margin-right: 2px;
}

.addr-val {
  color: inherit;
}

.loc.origin {
  width: min-content;
  font-weight: 600;
}

.loc.dest {
  color: var(--el-color-primary);
  font-weight: 600;
}

.arrow-icon {
  font-size: 0.8rem;
  color: var(--el-text-color-secondary);
}

.date-stacked {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 0.82rem;
}

.date-row {
  display: flex;
  gap: 4px;
}

.date-label {
  color: var(--el-text-color-secondary);
  font-size: 0.75rem;
  width: 34px;
}

.date-val {
  font-family: monospace;
}

.method-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sub-text {
  font-size: 0.78rem;
  color: var(--el-text-color-secondary);
}

.weight-cell {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.gross-weight {
  font-weight: 600;
}

.usd-val {
  font-size: 0.8rem;
  color: #10b981;
}

.action-buttons {
  display: flex;
  justify-content: center;
  gap: 4px;
}

.pagination-container {
  margin-top: 18px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}

.total-text {
  font-size: 0.85rem;
  color: var(--el-text-color-secondary);
}

/* Import Dialog Styling */
.import-hint {
  font-size: 0.88rem;
  line-height: 1.5;
  color: var(--el-text-color-secondary);
  margin-bottom: 16px;
}

.import-result-summary {
  margin-top: 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.warnings-box {
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color);
  border-radius: 8px;
  padding: 12px;
}

.warning-title {
  margin: 0 0 10px 0;
  font-size: 0.9rem;
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--el-color-warning);
}

/* Detail Drawer */
.detail-container {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.detail-section h4 {
  margin: 0 0 12px 0;
  font-size: 0.95rem;
  color: var(--el-color-primary);
  border-bottom: 1px solid var(--el-border-color-lighter);
  padding-bottom: 6px;
}

.kv-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
  font-size: 0.85rem;
}

.kv-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.kv-item.full-width {
  grid-column: 1 / -1;
}

.kv-item .k {
  color: var(--el-text-color-secondary);
  font-size: 0.75rem;
}

.text-pre {
  white-space: pre-line;
}

.text-accent {
  color: var(--el-color-primary);
}

.field-hint {
  font-size: 0.75rem;
  color: var(--el-text-color-secondary);
  margin-top: 2px;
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

.form-tabs {
  border-radius: 8px;
  overflow: hidden;
}

:deep(.form-tabs .el-tabs__content) {
  padding: 18px 14px 6px 14px;
  max-height: 62vh;
  overflow-y: auto;
}

@media (max-width: 768px) {
  .filter-grid {
    grid-template-columns: 1fr;
  }

  .filter-actions {
    width: 100%;
    justify-content: stretch;
    flex-wrap: wrap;
  }

  .filter-actions .el-button {
    flex: 1 1 auto;
  }

  .action-toolbar {
    justify-content: stretch;
    flex-wrap: wrap;
  }

  .action-toolbar .el-button {
    flex: 1 1 auto;
    width: 100%;
  }

  .pagination-container {
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }

  .kv-grid {
    grid-template-columns: 1fr;
  }
}
</style>
