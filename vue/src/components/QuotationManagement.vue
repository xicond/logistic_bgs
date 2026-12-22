<template>
  <div class="quotation-management">
    <!-- Filter Panel -->
    <div class="glass-panel filter-panel">
      <div class="filter-grid">
        <div class="filter-item">
          <label class="filter-label">Origin</label>
          <el-input v-model="filter.origin_name" placeholder="Origin..." clearable tabindex="6"
            @keyup.enter="handleSearch" @clear="handleSearch" />
        </div>

        <div class="filter-item">
          <label class="filter-label">Destination</label>
          <el-input v-model="filter.destination_name" placeholder="Destination..." clearable tabindex="7"
            @keyup.enter="handleSearch" @clear="handleSearch" />
        </div>

        <div class="filter-item">
          <label class="filter-label">Carrier</label>
          <el-select v-model="filter.carrier_code" placeholder="All Carriers" clearable filterable allow-create
            default-first-option :filter-method="handleCarrierFilter" tabindex="8" style="width: 100%"
            @change="handleSearch">
            <el-option v-for="item in filteredCarrierOptions" :key="item.value" :label="item.label" :value="item.value">
              <div style="display: flex; justify-content: space-between; align-items: center; gap: 8px;">
                <span style="font-weight: bold; font-family: monospace;">{{ item.label }}</span>
                <span style="color: var(--el-text-color-secondary); font-size: 12px;">{{ item.fullName }}</span>
              </div>
            </el-option>
          </el-select>
        </div>

        <div class="filter-item">
          <label class="filter-label">Client</label>
          <el-select v-model="filter.client_id" placeholder="All Clients" clearable filterable remote
            :remote-method="handleClientFilterSearch" :loading="clientFilterLoading" tabindex="2" style="width: 100%"
            @change="handleClientFilterChange" @clear="handleClientFilterClear">
            <el-option v-for="c in clientOptions" :key="c.client_id" :label="c.nama" :value="c.client_id" />
            <template #footer>
              <div class="select-pagination">
                <el-button size="small" text :disabled="clientFilterPage <= 1 || clientFilterLoading"
                  @click.stop="prevClientFilterPage">
                  <el-icon>
                    <ArrowLeft />
                  </el-icon>
                </el-button>
                <span class="pagination-info">
                  Page {{ clientFilterPage }} / {{ totalClientFilterPages }} ({{ clientFilterTotal }})
                </span>
                <el-button size="small" text
                  :disabled="clientFilterPage >= totalClientFilterPages || clientFilterLoading"
                  @click.stop="nextClientFilterPage">
                  <el-icon>
                    <ArrowRight />
                  </el-icon>
                </el-button>
              </div>
            </template>
          </el-select>
        </div>

        <div class="filter-item">
          <label class="filter-label">Shipping Method</label>
          <el-select v-model="filter.shipping_method" placeholder="All Methods" clearable tabindex="3"
            style="width: 100%" @change="handleSearch">
            <el-option label="Air Domestic" value="Air Domestic" />
            <el-option label="Air International" value="Air International" />
            <el-option label="Cargo Domestic" value="Cargo Domestic" />
            <el-option label="Cargo International" value="Cargo International" />
            <el-option label="Sea Domestic" value="Sea Domestic" />
            <el-option label="Sea International" value="Sea International" />
          </el-select>
        </div>

        <div class="filter-item">
          <label class="filter-label">Commodity</label>
          <el-select v-model="filter.commodity" placeholder="All Commodities" clearable filterable tabindex="4"
            style="width: 100%" @change="handleSearch">
            <el-option v-for="item in commodityOptions" :key="item" :label="item" :value="item" />
          </el-select>
        </div>

        <div class="filter-item">
          <label class="filter-label">Status</label>
          <el-select v-model="filter.status" multiple :collapse-tags="false" collapse-tags-tooltip
            placeholder="All Status" clearable tabindex="5" style="width: 100%" @change="handleSearch">
            <template #tag>
              <el-tag v-for="item in (Array.isArray(filter.status) ? filter.status : [])" :key="item"
                :type="getStatusTagType(item)" effect="dark" size="small" round closable
                @close="removeStatusFilterTag(item)">
                {{ item }}
              </el-tag>
            </template>
            <el-option v-for="item in STATUS_OPTIONS" :key="item" :label="item" :value="item">
              <el-tag :type="getStatusTagType(item)" effect="dark" size="small" round>
                {{ item }}
              </el-tag>
            </el-option>
          </el-select>
        </div>

        <div class="filter-item">
          <label class="filter-label">Search</label>
          <el-input v-model="filter.search" placeholder="No, client, commodity..." clearable tabindex="1"
            @clear="handleSearch" @keyup.enter="handleSearch">
            <template #prefix>
              <el-icon>
                <Search />
              </el-icon>
            </template>
          </el-input>
        </div>

        <div class="filter-actions">
          <el-button type="primary" plain tabindex="9" @click="handleSearch">
            <el-icon>
              <Filter />
            </el-icon> Filter
          </el-button>
          <el-button plain tabindex="10" @click="resetFilter">
            <el-icon>
              <Refresh />
            </el-icon> Reset
          </el-button>
        </div>
      </div>

      <!-- Action Toolbar -->
      <div class="action-toolbar">
        <el-button v-if="canCreate('quotation')" type="primary" class="add-btn" :disabled="!isOnline" tabindex="8"
          @click="openCreateDialog">
          <el-icon>
            <Plus />
          </el-icon>&nbsp;New Quotation
        </el-button>
        <!-- Import PDF Button (Disabled/Commented per user request) -->
        <!--
        <el-button v-if="canImportQuotation" type="success" plain tabindex="9" @click="openImportPdfDialog">
          <el-icon>
            <Upload />
          </el-icon>&nbsp;Import PDF
        </el-button>
        -->
        <el-button v-if="canImportQuotation" type="warning" plain :disabled="!isOnline" tabindex="10"
          @click="openImportExcelDialog">
          <el-icon>
            <UploadFilled />
          </el-icon>&nbsp;Import Excel
        </el-button>
        <el-button type="info" plain tabindex="11" :loading="templateLoading" @click="downloadExcelTemplate">
          <el-icon>
            <Download />
          </el-icon>&nbsp;Excel Template
        </el-button>
        <!-- Background SSE Import Jobs Notification & Drawer (Disabled/Commented per user request) -->
        <!--
        <el-badge v-if="canImportQuotation" :value="pendingJobsCount" :hidden="pendingJobsCount === 0" type="primary">
          <el-button plain tabindex="12" @click="openJobsDrawer">
            <el-icon>
              <Timer />
            </el-icon>&nbsp;Import Jobs ({{ pendingJobsCount }})
          </el-button>
        </el-badge>
        -->
      </div>
    </div>

    <!-- Data Table Panel -->
    <div class="glass-panel table-panel">
      <el-table v-loading="loading" :data="quotations" style="width: 100%"
        empty-text="No quotations found matching criteria" class="custom-table">
        <el-table-column v-if="!isMobile" type="index"
          :index="(i: number) => ((filter.page || 1) - 1) * (filter.limit || 10) + i + 1" label="No." width="60"
          align="center" />

        <el-table-column prop="quotation_no" label="Quotation No." min-width="190">
          <template #default="{ row }">
            <div class="code-badge">
              <span class="font-mono font-bold">{{ row.quotation_no }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="client_name" label="Client" min-width="210">
          <template #default="{ row }">
            <div class="client-cell">
              <span class="client-name font-bold">{{ row.client_name }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="commodity" label="Commodity" min-width="160">
          <template #default="{ row }">
            <div class="commodity-tags-cell">
              <el-tag v-for="c in splitCommodities(row.commodity)" :key="c"
                :type="c.toLowerCase().includes('gold') ? 'warning' : 'info'" effect="plain" size="small"
                class="commodity-tag-pill">
                {{ c }}
              </el-tag>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="status" label="Status" width="120" align="center">
          <template #default="{ row }">
            <el-tag :type="getStatusTagType(row.status)" effect="dark" size="small" round class="status-tag">
              <el-icon v-if="isStatusLocked(row.status)" style="margin-right: 3px; vertical-align: middle;">
                <Lock />
              </el-icon>
              {{ row.status || 'Draft' }}
            </el-tag>
            <div v-if="row.accepted_date" class="text-xs text-secondary mt-0.5" style="font-size: 11px;">
              {{ formatDate(row.accepted_date) }}
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="shipping_method" label="Shipping Method" width="160">
          <template #default="{ row }">
            <el-tag :type="row.shipping_method.toLowerCase().includes('international') ? 'warning' : 'primary'"
              effect="light" round>
              {{ row.shipping_method }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="Validity" width="140">
          <template #default="{ row }">
            <div class="validity-cell text-sm">
              <div>{{ row.validity_date ? formatDate(row.validity_date) : (row.quotation_validity || '-') }}</div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="remark" label="Note Reference" min-width="150" show-overflow-tooltip>
          <template #default="{ row }">
            <span class="text-sm text-secondary">{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>

        <!-- <el-table-column label="Routes" width="90" align="center">
          <template #default="{ row }">
            <el-badge v-if="row.routes && row.routes.length > 0" :value="row.routes.length" type="primary"
              class="badge-inline" />
            <span v-else class="text-xs text-muted">-</span>
          </template>
        </el-table-column> -->

        <el-table-column label="Actions" width="220" align="right" :fixed="isDesktop ? 'right' : false">
          <template #default="{ row }">
            <div class="action-btn-group">
              <el-tooltip content="View Quotation Document" placement="top">
                <el-button size="small" type="primary" plain circle @click="openPreviewDialog(row)">
                  <el-icon>
                    <Document />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <el-tooltip content="Export to Excel" placement="top">
                <el-button size="small" type="success" plain circle
                  :loading="exportingId === (row.quotation_id || row.id)" :disabled="!isOnline"
                  @click="handleExportExcel(row)">
                  <el-icon>
                    <Download />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <el-tooltip v-if="canUpdate('quotation') && row.status === 'Expired'" content="Archive Quotation"
                placement="top">
                <el-button size="small" type="info" plain circle :loading="archivingId === (row.quotation_id || row.id)"
                  :disabled="!isOnline" @click="confirmArchive(row)">
                  <el-icon>
                    <Box />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <el-tooltip v-if="canUpdate('quotation')"
                :content="!isQuotationAdmin && row.status === 'Rejected' ? 'Quotation dengan status Rejected terkunci' : (!isQuotationAdmin && row.status === 'Expired' ? 'Quotation dengan status Expired tidak dapat dirubah (hanya dapat diarsipkan)' : (!isQuotationAdmin && isArchivedStatus(row.status) ? 'Quotation dengan status Archived terkunci sepenuhnya' : 'Edit Quotation'))"
                placement="top">
                <el-button size="small"
                  :type="!isQuotationAdmin && (row.status === 'Expired' || row.status === 'Rejected' || isArchivedStatus(row.status)) ? 'info' : 'warning'"
                  plain circle
                  :disabled="!isQuotationAdmin && (row.status === 'Expired' || row.status === 'Rejected' || isArchivedStatus(row.status))"
                  @click="openEditDialog(row)">
                  <el-icon>
                    <Edit />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <el-tooltip v-if="canDelete('quotation')"
                :content="!isQuotationAdmin && !canDeleteStatus(row.status) ? 'Hanya quotation berstatus Draft yang dapat dihapus' : 'Delete Quotation'"
                placement="top">
                <el-button size="small" type="danger" plain circle
                  :disabled="(!isQuotationAdmin && !canDeleteStatus(row.status)) || !isOnline"
                  @click="confirmDelete(row)">
                  <el-icon>
                    <Delete />
                  </el-icon>
                </el-button>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination -->
      <div class="pagination-footer">
        <span class="total-text font-mono text-xs">Total: {{ totalItems }} quotations</span>
        <el-pagination v-model:current-page="filter.page" v-model:page-size="filter.limit" :page-sizes="[10, 20, 50]"
          :total="totalItems" :layout="paginationLayout" :small="!isDesktop" :pager-count="isDesktop ? 7 : 5" background
          @size-change="handleSizeChange" @current-change="handlePageChange" />
      </div>
    </div>

    <!-- Quotation Document View / Preview Modal -->
    <el-dialog v-if="previewDialogMounted" v-model="previewDialogVisible" title="Quotation Document View"
      :width="isTabletOrMobile ? '94vw' : '900px'" class="quotation-preview-dialog" align-center
      @opened="handlePreviewOpened" @closed="handlePreviewClosed">
      <!-- Tablet & Mobile Zoom / Scale Controls -->
      <div v-if="isTabletOrMobile" class="doc-zoom-toolbar">
        <span class="zoom-badge">
          Scale: {{ Math.round(effectiveScale * 100) }}%
        </span>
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
            <div v-if="previewItem" v-loading="previewLoading" class="document-container printable-area"
              ref="docContainerRef">
              <!-- Document Header -->
              <div class="doc-header">
                <div class="doc-brand">
                  <BrandLogo :size="44" :adaptive="false" color="#1e3a8a" :glow="false" class="doc-logo" />
                  <div class="brand-badge-box">
                    <span class="brinks-logo-text">BRINKS</span>
                    <span class="sub-brand">Secure Logistics Worldwide.</span>
                  </div>
                </div>
                <div class="doc-title-block">
                  <h2 class="doc-title">QUOTATION</h2>
                  <div class="doc-ref font-mono">{{ previewItem.quotation_no }}</div>
                </div>
              </div>

              <!-- Master Header Information Table -->
              <div class="doc-meta-table">
                <div class="meta-row">
                  <div class="meta-label">Client</div>
                  <div class="meta-value font-bold">{{ previewItem.client_name }}</div>
                </div>
                <div class="meta-row">
                  <div class="meta-label">Shipping Method</div>
                  <div class="meta-value">{{ previewItem.shipping_method }}</div>
                </div>
                <div class="meta-row">
                  <div class="meta-label">Commodity</div>
                  <div class="meta-value">{{ splitCommodities(previewItem.commodity).join(', ') || '-' }}</div>
                </div>
                <div class="meta-row">
                  <div class="meta-label">Quotation Validity</div>
                  <div class="meta-value">
                    {{ previewItem.quotation_validity || (previewItem.validity_date ?
                      formatDate(previewItem.validity_date)
                      :
                      '-')
                    }}
                  </div>
                </div>
                <div v-if="previewItem.accepted_date" class="meta-row">
                  <div class="meta-label">Accepted Date</div>
                  <div class="meta-value font-semibold" style="color: var(--el-color-success);">
                    {{ formatDate(previewItem.accepted_date) }}
                  </div>
                </div>
                <div v-if="previewItem.remark" class="meta-row">
                  <div class="meta-label">Note Reference</div>
                  <div class="meta-value">{{ previewItem.remark }}</div>
                </div>
              </div>

              <!-- Pricing Section -->
              <div class="doc-pricing-section">
                <h3 class="section-title">Pricing:</h3>

                <div v-if="!previewItem.routes || previewItem.routes.length === 0" class="empty-routes-notice">
                  No routing details specified.
                </div>

                <div v-for="(route, rIdx) in previewItem.routes" :key="route.route_id || rIdx"
                  class="route-pricing-block">
                  <div class="route-pricing-header">
                    <span class="route-title-text">{{ formatRouteTitle(route.route_name, rIdx) }}</span>
                    <el-tag v-if="route.route_type" size="small" effect="plain" type="info" class="ml-2 font-mono">
                      {{ route.route_type.toUpperCase() }}
                    </el-tag>
                    <span
                      v-if="route.origin_name || route.destination_name || route.origin_post_code || route.dest_post_code"
                      class="route-carrier-pill font-mono">
                      {{ route.origin_name || route.origin_post_code || '-' }} {{ route.viseverse ? '⇄' : '&rarr;' }} {{
                        route.destination_name || route.dest_post_code || '-' }}
                    </span>
                    <el-tag v-if="route.viseverse" size="small" type="success" effect="plain" class="font-mono">
                      VICE VERSA
                    </el-tag>
                    <span v-if="route.carrier_code" class="route-carrier-pill font-mono">Carrier: {{ route.carrier_code
                    }}</span>
                  </div>

                  <table class="doc-price-table">
                    <thead>
                      <tr>
                        <th style="width: 35%">Charge Name</th>
                        <th style="width: 25%">Value Tier Range</th>
                        <th style="width: 20%">Rate / Price</th>
                        <th style="width: 20%">Matrix</th>
                      </tr>
                    </thead>
                    <tbody>
                      <tr v-for="(p, pIdx) in route.pricing_items" :key="p.item_id || pIdx">
                        <td class="font-bold">
                          {{ p.charge_name }}
                          <el-tag v-if="p.charge_denom === 'Percent'" size="small" type="success" effect="light"
                            class="ml-2">Percent</el-tag>
                          <el-tag v-if="p.is_include_vat === '1_1' || (p.is_include_vat as any) === true" size="small"
                            type="warning" effect="light" class="ml-2">1.1% VAT</el-tag>
                          <el-tag v-else-if="p.is_include_vat === '11'" size="small" type="primary" effect="light"
                            class="ml-2">11% VAT</el-tag>
                        </td>
                        <td class="text-xs font-mono">
                          <span v-if="p.charge_matrix === 'per_additional_kg' && hasTierValue(p.min_value_tier)">
                            &gt; {{ p.min_value_tier }} Kg (excess)
                          </span>
                          <span
                            v-else-if="p.charge_matrix === 'progressive_val_per_base' && hasTierValue(p.min_value_tier) && hasMaxTierValue(p.max_value_tier)">
                            &gt; {{ p.min_value_tier }} USD (Interval: {{ p.max_value_tier }})
                          </span>
                          <span
                            v-else-if="p.charge_matrix === 'progressive_val_per_base' && hasTierValue(p.min_value_tier)">
                            &gt; {{ p.min_value_tier }} USD (excess)
                          </span>
                          <span
                            v-else-if="isTieringMatrix(p.charge_matrix) && hasTierValue(p.min_value_tier) && hasMaxTierValue(p.max_value_tier)">
                            {{ p.min_value_tier }} - {{ p.max_value_tier }}
                          </span>
                          <span v-else-if="isTieringMatrix(p.charge_matrix) && hasTierValue(p.min_value_tier)">
                            &gt;= {{ p.min_value_tier }} Up
                          </span>
                          <span v-else-if="isTieringMatrix(p.charge_matrix) && hasMaxTierValue(p.max_value_tier)">
                            &lt;= {{ p.max_value_tier }}
                          </span>
                          <span v-else>-</span>
                        </td>
                        <td class="rate-val font-mono">
                          <span
                            v-if="p.charge_denom === 'Percent' && p.rate_amount !== null && p.rate_amount !== undefined">
                            {{ p.rate_amount }}%
                          </span>
                          <span v-else-if="p.rate_amount !== null && p.rate_amount !== undefined">
                            {{ p.charge_denom || 'USD' }} {{ formatNumber(p.rate_amount) }}
                          </span>
                          <span v-else>-</span>
                        </td>
                        <td class="unit-val text-xs font-mono">{{ formatMatrix(p.charge_matrix) }}</td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </div>


            </div>
          </div>
        </div>
      </div>
      <template #footer>
        <el-button @click="previewDialogVisible = false">Close</el-button>
        <el-button v-if="previewItem" type="success" plain
          :loading="exportingId === (previewItem.quotation_id || previewItem.id)"
          @click="handleExportExcel(previewItem)">
          <el-icon>
            <Download />
          </el-icon> Export Excel
        </el-button>
        <el-button type="primary" @click="handlePrint">
          <el-icon>
            <Printer />
          </el-icon> Print / Export
        </el-button>
      </template>
    </el-dialog>

    <!-- Create / Edit Quotation Drawer/Modal -->
    <el-dialog v-if="editDialogMounted" v-model="editDialogVisible"
      :title="isEditing ? 'Edit Quotation' : 'Create New Quotation'" :width="'min(980px, 95vw)'"
      class="quotation-form-dialog" @closed="handleEditDialogClosed">
      <el-alert v-if="isEditing && isExpired && !isQuotationAdmin"
        title="Quotation ini berstatus Expired. Data terkunci dan hanya dapat diarsipkan (Archived)." type="warning"
        :closable="false" show-icon style="margin-bottom: 16px;">
        <template #default>
          <div style="margin-top: 8px;">
            <el-button size="small" type="warning" :loading="archivingId === editingId"
              @click="archiveCurrentQuotation">
              <el-icon style="margin-right: 4px;">
                <Box />
              </el-icon> Arsipkan Quotation Sekarang
            </el-button>
          </div>
        </template>
      </el-alert>
      <el-alert v-else-if="isEditing && isArchived && !isQuotationAdmin"
        title="Quotation ini berstatus Archived. Semua data dan status terkunci permanen." type="info" :closable="false"
        show-icon style="margin-bottom: 16px;" />
      <el-alert v-else-if="isEditing && isQuotationAdmin && (isExpired || isArchived)"
        title="Mode Administrator: Anda memiliki izin quotation:admin untuk mengubah data dan status tanpa batasan."
        type="info" :closable="false" show-icon style="margin-bottom: 16px;" />
      <el-form ref="formRef" :model="form" :rules="formRules" label-position="top" class="quotation-form"
        :disabled="!isQuotationAdmin && isEditing && (isExpired || isArchived)">
        <!-- Header Info Group -->
        <div class="form-section-title">
          <el-icon>
            <Document />
          </el-icon> General Quotation Information
        </div>

        <div class="form-grid-3">
          <el-form-item v-if="editingId" label="Quotation No." prop="quotation_no">
            <el-input v-model="form.quotation_no" disabled placeholder="e.g. BGS/QUO/2026/10/0001" />
          </el-form-item>

          <el-form-item label="Client" prop="client_name" required>
            <el-select v-model="selectedClientValue" placeholder="Search or Select Client..." filterable remote
              :remote-method="handleClientFilterSearch" :loading="clientFilterLoading" style="width: 100%"
              @change="handleClientSelectChange">
              <el-option v-for="c in clientOptions" :key="c.client_id" :label="c.nama" :value="c.client_id" />
              <template #footer>
                <div class="select-pagination">
                  <el-button size="small" text :disabled="clientFilterPage <= 1 || clientFilterLoading"
                    @click.stop="prevClientFilterPage">
                    <el-icon>
                      <ArrowLeft />
                    </el-icon>
                  </el-button>
                  <span class="pagination-info">
                    Page {{ clientFilterPage }} / {{ totalClientFilterPages }} ({{ clientFilterTotal }})
                  </span>
                  <el-button size="small" text
                    :disabled="clientFilterPage >= totalClientFilterPages || clientFilterLoading"
                    @click.stop="nextClientFilterPage">
                    <el-icon>
                      <ArrowRight />
                    </el-icon>
                  </el-button>
                </div>
              </template>
            </el-select>
          </el-form-item>

          <el-form-item label="Client Display Name" prop="client_name" required>
            <el-input v-model="form.client_name" placeholder="Full legal client name" />
          </el-form-item>
        </div>

        <div class="form-grid-3">
          <el-form-item label="Shipping Method" prop="shipping_method" required>
            <el-select v-model="form.shipping_method" placeholder="Select method" style="width: 100%">
              <el-option label="Air Domestic" value="Air Domestic" />
              <el-option label="Air International" value="Air International" />
              <el-option label="Cargo Domestic" value="Cargo Domestic" />
              <el-option label="Cargo International" value="Cargo International" />
              <el-option label="Sea Domestic" value="Sea Domestic" />
              <el-option label="Sea International" value="Sea International" />
            </el-select>
          </el-form-item>

          <el-form-item label="Commodity" prop="commodity" required>
            <el-select v-model="formCommodities" multiple filterable collapse-tags collapse-tags-tooltip
              :max-collapse-tags="3" placeholder="Select commodity" style="width: 100%" @change="handleCommodityChange">
              <el-option v-for="item in formCommodityOptions" :key="item" :label="item" :value="item" />
            </el-select>
          </el-form-item>

          <el-form-item label="Status" prop="status">
            <el-select v-model="form.status" style="width: 100%" @change="handleStatusChange"
              @visible-change="handleHeaderDropdownVisibleChange">
              <el-option v-for="opt in availableStatusOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
            </el-select>
          </el-form-item>
        </div>

        <div class="form-grid-2">
          <el-form-item label="Quotation Validity Text">
            <el-input v-model="form.quotation_validity" placeholder="e.g. 20th May 2025" />
          </el-form-item>

          <el-form-item label="Validity Date">
            <el-date-picker v-model="form.validity_date" type="date" placeholder="Select expiration date"
              value-format="YYYY-MM-DD" format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
        </div>

        <el-form-item label="Note Reference" prop="remark">
          <el-input v-model="form.remark" type="textarea" :rows="2"
            placeholder="e.g. Note reference or additional remarks..." />
        </el-form-item>

        <!-- Routes & Pricing Items Dynamic Management -->
        <div class="form-section-title routes-section-header">
          <div class="section-title-left">
            <el-icon>
              <Location />
            </el-icon>
            <span>Routing & Pricing Structure&nbsp;</span>
            <el-tag size="small" type="info" round effect="plain" class="route-count-tag">
              {{ form.routes.length }} {{ form.routes.length === 1 ? 'Route' : 'Routes' }}
            </el-tag>
          </div>
          <div class="routes-header-actions">
            <el-input v-if="form.routes.length > 5" v-model="routeSearchQuery" placeholder="Filter routes..." clearable
              size="small" class="route-filter-input" style="width: 170px; margin-right: 8px;">
              <template #prefix>
                <el-icon>
                  <Search />
                </el-icon>
              </template>
            </el-input>
            <el-button-group size="small" v-if="form.routes.length > 1" style="margin-right: 8px;">
              <template v-if="isExpandingRoutes">
                <el-button type="warning" plain @click="stopRouteBatch">
                  <el-icon class="is-loading" style="margin-right: 4px;">
                    <Loading />
                  </el-icon>
                  Stop Expanding ({{ currentRouteBatchIndex }}/{{ routeBatchTargetCount }})
                </el-button>
              </template>
              <template v-else-if="isCollapsingRoutes">
                <el-button type="warning" plain @click="stopRouteBatch">
                  <el-icon class="is-loading" style="margin-right: 4px;">
                    <Loading />
                  </el-icon>
                  Stop Collapsing ({{ currentRouteBatchIndex }}/{{ routeBatchTargetCount }})
                </el-button>
              </template>
              <template v-else>
                <el-button @click="expandAllRoutes">Expand All</el-button>
                <el-button @click="collapseAllRoutes">Collapse All</el-button>
              </template>
            </el-button-group>
            <el-button v-if="canAddDeleteRouteAndPricing" type="success" size="small" plain :disabled="!isOnline"
              @click="addRoute">
              <el-icon>
                <Plus />
              </el-icon> Add Route
            </el-button>
            <el-tag v-else-if="isIssued" type="warning" effect="plain" class="route-lock-badge">
              <el-icon>
                <Lock />
              </el-icon>&nbsp;Structure Locked
            </el-tag>
            <el-tag v-else-if="isLocked" type="danger" effect="plain" class="route-lock-badge">
              <el-icon>
                <Lock />
              </el-icon>&nbsp;Locked
            </el-tag>
          </div>
        </div>

        <el-alert v-if="editDialogLoading" title="Loading routes & pricing items... Please wait before saving."
          type="info" :closable="false" show-icon style="margin-bottom: 12px;" />

        <div v-else-if="form.routes.length === 0" class="no-routes-alert">
          <el-alert title="At least one route with pricing items should be defined for quotation." type="info"
            :closable="false" show-icon />
        </div>

        <div v-for="(r) in displayedRoutes" :key="r._uid" class="route-builder-card"
          :class="{ 'is-collapsed': r.collapsed }">
          <div class="route-builder-header">
            <div class="route-header-left" @click="toggleRouteCollapse(r)">
              <el-button size="small" text circle class="collapse-toggle-btn">
                <el-icon>
                  <ArrowDown v-if="!r.collapsed" />
                  <ArrowRight v-else />
                </el-icon>
              </el-button>
              <div class="route-badge">Route #{{ form.routes.length - getRouteIndex(r) }}</div>
              <div class="route-summary-text">
                <!-- <span class="route-title-preview">&nbsp;{{ r.route_name || 'Untitled Route' }}</span> -->
                <span v-if="r.carrier_code" class="route-meta-tag carrier-tag">&nbsp;{{ r.carrier_code }}</span>
                <span
                  v-if="r.origin || r.destination || r.origin_name || r.destination_name || r.origin_post_code || r.dest_post_code"
                  class="route-meta-tag dir-tag">
                  &nbsp;{{ r.origin || r.origin_name || r.origin_post_code || '?' }} {{ r.viseverse ? '⇄' : '→' }} {{
                    r.destination || r.destination_name || r.dest_post_code || '?' }}
                </span>
                <span v-if="r.viseverse" class="route-meta-tag dir-tag font-bold">
                  &nbsp;⇄ Vice Versa
                </span>
                <span class="route-meta-tag items-count" v-if="!isMobile">
                  &nbsp;({{ (r.pricing_items || []).length }} charge{{ (r.pricing_items || []).length === 1 ? '' : 's'
                  }})
                </span>
              </div>
            </div>

            <div class="route-header-actions">
              <el-button-group size="small">
                <el-button size="small" :disabled="isLocked || !canAddDeleteRouteAndPricing || getRouteIndex(r) === 0"
                  title="Move Up" aria-label="Move Up" @click.stop="moveRoute(getRouteIndex(r), 'up')">
                  <el-icon>
                    <Top />
                  </el-icon>
                </el-button>
                <el-button size="small"
                  :disabled="isLocked || !canAddDeleteRouteAndPricing || getRouteIndex(r) === form.routes.length - 1"
                  title="Move Down" aria-label="Move Down" @click.stop="moveRoute(getRouteIndex(r), 'down')">
                  <el-icon>
                    <Bottom />
                  </el-icon>
                </el-button>
                <el-button v-if="canAddDeleteRouteAndPricing" size="small" title="Duplicate Route"
                  aria-label="Duplicate Route" :disabled="!isOnline" @click.stop="duplicateRoute(getRouteIndex(r))">
                  <el-icon>
                    <CopyDocument />
                  </el-icon>
                </el-button>
                <el-button v-if="canAddDeleteRouteAndPricing" size="small" type="danger" plain title="Delete Route"
                  aria-label="Delete Route" :disabled="!isOnline" @click.stop="removeRoute(getRouteIndex(r))">
                  <el-icon>
                    <Delete />
                  </el-icon>
                </el-button>
              </el-button-group>
            </div>
          </div>

          <div v-if="!r.collapsed" class="route-builder-body">
            <div class="route-inputs-line">
              <el-input v-model="r.route_name" placeholder="Route Name (e.g. Jakarta - Hongkong by SQ)"
                class="route-input-name" :disabled="isLocked" />
              <el-select v-model="r.route_type" placeholder="Route Type" class="route-input-type" :disabled="isLocked"
                @change="handleRouteTypeChange(r)">
                <el-option label="Domestic" value="domestic" />
                <el-option label="Export" value="export" />
                <el-option label="Import" value="import" />
                <!-- <el-option label="Vaulting" value="vaulting" /> hid -->
              </el-select>
              <el-select v-model="r.carrier_code" filterable allow-create default-first-option clearable
                :filter-method="handleCarrierFilter" placeholder="Carrier (SQ, GA, CX)" class="route-input-carrier"
                :disabled="isLocked">
                <el-option v-for="item in filteredCarrierOptions" :key="item.value" :label="item.label"
                  :value="item.value">
                  <div style="display: flex; justify-content: space-between; align-items: center; gap: 8px;">
                    <span style="font-weight: bold; font-family: monospace;">{{ item.label }}</span>
                    <span style="color: var(--el-text-color-secondary); font-size: 12px;">{{ item.fullName }}</span>
                  </div>
                </el-option>
              </el-select>
              <el-input v-model="r.origin" placeholder="Origin" class="route-input-origin"
                @input="(val: string) => handleOriginInput(r, val)" :disabled="isLocked" />
              <el-input v-model="r.destination" placeholder="Destination" class="route-input-dest"
                @input="(val: string) => handleDestInput(r, val)" :disabled="isLocked" />
              <el-tooltip
                :content="isViseverseDisabled(r) ? 'Vice Versa tidak berlaku untuk rute Export / Import' : 'Vice Versa: Cocokkan rute bolak-balik (Origin ⇄ Destination)'"
                placement="top">
                <el-checkbox v-model="r.viseverse" label="Vice Versa (⇄)" border class="route-input-viseverse"
                  :disabled="isLocked || isViseverseDisabled(r)" />
              </el-tooltip>
            </div>

            <!-- Pricing Items for this route -->
            <div class="route-pricing-builder">
              <div class="pricing-items-header">
                <div class="pricing-title-wrap">
                  <span class="pricing-title-text">Pricing Items Breakdown</span>
                  <el-tag size="small" type="primary" round effect="plain" class="pricing-count-tag">
                    {{ (r.pricing_items || []).length }} item{{ (r.pricing_items || []).length === 1 ? '' : 's' }}
                  </el-tag>
                </div>
                <el-button v-if="canAddDeleteRouteAndPricing" type="primary" size="small" plain :disabled="!isOnline"
                  @click="addPricingItem(getRouteIndex(r))">
                  <el-icon>
                    <Plus />
                  </el-icon> Add Pricing Item
                </el-button>
                <el-tag v-else-if="isIssued" size="small" type="warning" effect="plain" class="pricing-lock-badge">
                  <el-icon>
                    <Lock />
                  </el-icon>&nbsp;Edit Only
                </el-tag>
                <el-tag v-else-if="isLocked" size="small" type="danger" effect="plain" class="pricing-lock-badge">
                  <el-icon>
                    <Lock />
                  </el-icon>&nbsp;Locked
                </el-tag>
              </div>

              <div v-if="!r.pricing_items || r.pricing_items.length === 0" class="no-pricing-items-alert">
                <span>No pricing charges defined for this route. Click <strong>Add Pricing Item</strong> to configure
                  rates.</span>
              </div>

              <div v-for="(pi, pIdx) in getVisiblePricingItems(r)" :key="pi._uid || pIdx"
                v-memo="[pi._uid, pi.charge_name, pi.charge_denom, pi.rate_amount, pi.charge_matrix, pi.min_value_tier, pi.max_value_tier, pi.is_include_vat, isLocked, canAddDeleteRouteAndPricing, isOnline, chargeNameOptions]"
                class="pricing-item-card">
                <!-- Line 1: Item Index, Full-width Charge Name, and Action Buttons -->
                <div class="pi-header-row">
                  <span class="pi-badge">#{{ pIdx + 1 }}</span>
                  <div class="pi-name-field">
                    <el-select v-model="pi.charge_name" filterable allow-create default-first-option clearable
                      placeholder="Select or enter charge name" size="small" style="width: 100%" :disabled="isLocked">
                      <el-option v-for="name in getChargeNameSelectOptions(pi.charge_name)" :key="name" :label="name"
                        :value="name" />
                    </el-select>
                  </div>
                  <div class="pi-action-buttons">
                    <el-tooltip v-if="canAddDeleteRouteAndPricing" content="Remove Item" placement="top"
                      :show-after="300">
                      <el-button type="danger" size="small" link class="pi-btn-del" aria-label="Remove Item"
                        :disabled="!isOnline" @click="removePricingItem(getRouteIndex(r), pIdx)">
                        <el-icon>
                          <Close />
                        </el-icon>
                      </el-button>
                    </el-tooltip>
                    <el-icon v-else-if="isLocked" style="font-size: 14px; opacity: 0.7; color: var(--el-color-danger);">
                      <Lock />
                    </el-icon>
                  </div>
                </div>

                <!-- Line 2: Attributes Grid (Tier, Rate Amount, Denomination, Matrix, Tax Option) -->
                <div class="pi-details-grid">
                  <!-- Col 1: Denomination (USD, IDR, Percent) -->
                  <div class="pi-col pi-unit-col">
                    <div class="pi-col-label">Denomination</div>
                    <el-select v-model="pi.charge_denom" placeholder="Select Denomination" size="small"
                      class="pi-unit-select" :disabled="isLocked || isPercentOnlyMatrix(pi.charge_matrix)">
                      <el-option label="USD" value="USD" v-if="!isPercentOnlyMatrix(pi.charge_matrix)" />
                      <el-option label="IDR" value="IDR" v-if="!isPercentOnlyMatrix(pi.charge_matrix)" />
                      <el-option label="Percent (%)" value="Percent" v-if="pi.charge_matrix !== 'per_excess_weight'" />
                    </el-select>
                  </div>

                  <!-- Col 2: Rate Amount -->
                  <div class="pi-col pi-rate-col">
                    <div class="pi-col-label">Rate / Amount</div>
                    <div class="pi-rate-inputs">
                      <el-input-number v-model="pi.rate_amount"
                        :formatter="(val: number | string) => formatRateInputWithItem(val, pi)" :parser="parseRateInput"
                        @focus="onRateInputFocus(pi)" @blur="(e: FocusEvent) => onRateInputBlur(e, pi)"
                        :placeholder="pi.charge_denom === 'Percent' ? 'Rate %' : 'Amount'"
                        :precision="getRatePrecision(pi.charge_denom)" :step="getRateStep(pi.charge_denom)" :min="0"
                        :max="pi.charge_denom === 'Percent' ? 100 : undefined" size="small" controls-position="right"
                        class="pi-rate-amount-input" :disabled="isLocked" />
                    </div>
                  </div>

                  <!-- Col 3: Charge Matrix -->
                  <div class="pi-col pi-formula-col">
                    <div class="pi-col-label">Matrix</div>
                    <el-select v-model="pi.charge_matrix" @change="onChargeMatrixChange(pi)" placeholder="Select Matrix"
                      size="small" class="pi-formula-select" :disabled="isLocked">
                      <el-option label="per shipment" value="per_shipment" />
                      <el-option label="per kg" value="per_kg" />
                      <el-option label="per additional kg" value="per_additional_kg" />
                      <el-option label="per excess weight" value="per_excess_weight" />
                      <el-option label="per base" value="per_base" />
                      <el-option label="per vaulting" value="per_vaulting" />
                      <el-option label="per night" value="per_night" />
                      <el-option label="per night (H+1)" value="per_night_d2" />
                      <el-option label="progressive val per base" value="progressive_val_per_base" />
                      <!-- <el-option label="per value" value="per_value" /> -->
                      <el-option label="per month" value="per_month" />
                      <el-option label="per holiday" value="per_holiday" />
                      <!-- <el-option label="per holiday base" value="per_holiday_base" /> hid -->
                      <el-option label="per trip" value="per_trip" />
                    </el-select>
                  </div>

                  <!-- Col 4: Tier Range -->
                  <div class="pi-col pi-tier-col">
                    <div class="pi-col-label">
                      {{ pi.charge_matrix === 'per_additional_kg' ? 'Min Threshold' : (pi.charge_matrix ===
                        'progressive_val_per_base' ? 'Tier USD (Min – Interval)' : 'Tier Range (Min – Max)') }}
                    </div>
                    <div class="pi-tier-inputs">
                      <el-input-number v-model="pi.min_value_tier"
                        :placeholder="pi.charge_matrix === 'per_additional_kg' ? 'Min Kg' : (pi.charge_matrix === 'progressive_val_per_base' ? 'Min USD' : 'Min')"
                        :min="0" size="small" controls-position="right" class="pi-input-num" :value-on-clear="null"
                        :disabled="isLocked || (!isTieringMatrix(pi.charge_matrix) && pi.charge_matrix !== 'per_additional_kg')" />
                      <span class="pi-range-sep">–</span>
                      <el-input-number v-model="pi.max_value_tier"
                        :placeholder="pi.charge_matrix === 'progressive_val_per_base' ? 'Interval USD' : 'Max'" :min="0"
                        size="small" controls-position="right" class="pi-input-num" :value-on-clear="null"
                        :disabled="isLocked || !isTieringMatrix(pi.charge_matrix)" />
                    </div>
                  </div>

                  <!-- Col 5: VAT Option -->
                  <div class="pi-col pi-vat-col">
                    <div class="pi-col-label">VAT Option</div>
                    <el-select v-model="pi.is_include_vat" size="small" class="pi-vat-select" placeholder="None"
                      :disabled="isLocked">
                      <el-option label="None" :value="null" />
                      <el-option label="VAT 1,1%" value="1_1" />
                      <el-option label="VAT 11%" value="11" />
                    </el-select>
                  </div>
                </div>
              </div>

              <div v-if="(r.pricing_items || []).length > getVisiblePricingItems(r).length"
                :ref="(el) => setPricingSentinelRef(r._uid, el)" class="pricing-load-sentinel" />
            </div>
          </div>
        </div>

        <div v-if="displayedRoutes.length < filteredRoutes.length" class="load-more-routes-wrap">
          <span class="routes-progress-info">
            Showing {{ displayedRoutes.length }} of {{ filteredRoutes.length }} routes
          </span>
          <el-button size="small" type="primary" plain @click="loadMoreRoutesManual">
            Show More (+25)
          </el-button>
          <el-button size="small" text @click="showAllRoutesManual">
            Show All
          </el-button>
        </div>

      </el-form>

      <template #footer>
        <el-button @click="editDialogVisible = false">Cancel</el-button>
        <el-button v-if="isEditing && editingId" type="success" plain :loading="exportingId === editingId"
          :disabled="!isOnline" @click="handleExportExcelById(editingId)">
          <el-icon>
            <Download />
          </el-icon> Export Excel
        </el-button>
        <el-button v-if="isEditing && isExpired" type="warning" plain :loading="archivingId === editingId"
          :disabled="!isOnline" @click="archiveCurrentQuotation">
          <el-icon>
            <Box />
          </el-icon> Archive
        </el-button>
        <el-button type="primary" :loading="submitLoading || editDialogLoading"
          :disabled="editDialogLoading || (!isQuotationAdmin && isEditing && (isExpired || isArchived)) || !isOnline"
          @click="submitForm">
          <el-icon v-if="!submitLoading && !editDialogLoading">
            <Check />
          </el-icon> {{ editDialogLoading ? 'Loading Details...' : (isEditing ? 'Save Changes' : 'Create Quotation') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- Import PDF Dialog (Disabled/Commented per user request) -->
    <!--
    <el-dialog v-if="importPdfMounted" v-model="importPdfVisible"
      :title="isImporting ? 'Processing Quotation Import' : 'Import Quotation PDF'" width="560px"
      :close-on-click-modal="!isImporting" class="import-pdf-dialog">
      <div v-if="!isImporting" class="import-dialog-body">
        <p class="import-dialog-desc">
          Upload official Quotation PDF (Air Domestic or Air International).
          The server will run OCR parsing in a background worker and stream real-time progress.
        </p>

        <el-form label-position="top">
          <el-form-item label="Associate to Client (Optional)">
            <el-select v-model="importPdfClientId" placeholder="Auto-detect from PDF or Select Client..." clearable
              filterable style="width: 100%">
              <el-option v-for="c in clientOptions" :key="c.client_id" :label="c.nama" :value="c.client_id" />
            </el-select>
          </el-form-item>

          <el-form-item label="Quotation PDF Document" required>
            <el-upload class="pdf-uploader" drag action="#" accept=".pdf" :auto-upload="false" :show-file-list="true"
              :limit="1" :on-change="handlePdfFileChange">
              <el-icon class="el-icon--upload">
                <Upload />
              </el-icon>
              <div class="el-upload__text">
                Drop PDF file here or <em>click to browse</em>
              </div>
              <template #tip>
                <div class="el-upload__tip text-xs text-muted">
                  Supports signed and scanned PDF quotation files (.pdf)
                </div>
              </template>
            </el-upload>
          </el-form-item>
        </el-form>
      </div>

      <div v-else class="import-progress-container">
        <div class="progress-status-header">
          <el-icon class="is-loading" :size="28" color="#409eff" v-if="progressStatus === ''">
            <Loading />
          </el-icon>
          <el-icon :size="28" color="#67c23a" v-else-if="progressStatus === 'success'">
            <Check />
          </el-icon>
          <el-icon :size="28" color="#f56c6c" v-else>
            <Close />
          </el-icon>
          <div class="progress-text-block">
            <h4 class="progress-title">
              {{ progressStatus === 'success' ?
                'Import Complete!' : (progressStatus === 'exception' ? 'Extraction Failed' :
                  'Extracting Quotation Data...') }}
            </h4>
            <p class="progress-step-desc">{{ stepDescription }}</p>
          </div>
        </div>

        <el-progress :percentage="importProgress"
          :status="progressStatus === 'exception' ? 'exception' : (progressStatus === 'success' ? 'success' : undefined)"
          :stroke-width="16" striped :striped-flow="progressStatus === ''" style="margin: 20px 0 10px 0" />

        <div class="job-detail-row">
          <span class="text-xs text-muted">Job ID: <code>{{ activeJobId }}</code></span>
          <span class="text-xs text-muted" v-if="importPdfFile?.name">{{ importPdfFile.name }}</span>
        </div>
      </div>

      <template #footer>
        <template v-if="!isImporting">
          <el-button @click="importPdfVisible = false">Cancel</el-button>
          <el-button type="primary" :disabled="!importPdfFile" @click="handleImportPdfSubmit">
            <el-icon>
              <Upload />
            </el-icon> Start Background Import
          </el-button>
        </template>
        <template v-else>
          <el-button v-if="progressStatus === ''" plain @click="importPdfVisible = false">
            Run in Background
          </el-button>
          <el-button v-else-if="progressStatus === 'exception'" type="danger" plain
            @click="importPdfVisible = false; isImporting = false">
            Close
          </el-button>
          <el-button v-else type="success" @click="handleImportCompleteClose">
            Done & View Quotation
          </el-button>
        </template>
      </template>
    </el-dialog>
    -->

    <!-- Import Excel Modal -->
    <el-dialog v-if="importExcelMounted" v-model="importExcelVisible" title="Import Quotations from Excel" width="650px"
      class="import-excel-dialog" destroy-on-close @closed="handleImportExcelClosed">
      <div class="import-dialog-body">
        <p class="import-dialog-desc">
          Upload Excel workbook (<code>.xlsx</code> or <code>.xls</code>) adhering to the standard Quotation
          Template. You can upload up to <strong>3 Excel files</strong> at once (max 20MB per file).
          Quotation details (Quotation No, Client Name, Shipping Method, Commodity, Validity) are configured in the top
          form, with routes and pricing items listed below.
          Imported quotations will automatically have their status set to <strong>Draft</strong>.
        </p>

        <el-upload ref="excelUploadRef" drag action="#" accept=".xlsx,.xls" :auto-upload="false" multiple :limit="3"
          :on-change="handleExcelFileChange" :on-remove="handleExcelFileRemove" :on-exceed="handleExcelExceed"
          class="upload-area">
          <el-icon class="el-icon--upload">
            <UploadFilled />
          </el-icon>
          <div class="el-upload__text">
            Drop up to 3 Excel files here or <em>click to browse</em>
          </div>
          <template #tip>
            <div class="el-upload__tip text-xs text-muted" style="margin-top: 8px;">
              Supported formats: .xlsx (Excelize) and .xls. Limit: max 3 files, 20MB per file.
            </div>
          </template>
        </el-upload>
      </div>

      <template #footer>
        <span class="dialog-footer">
          <el-button :disabled="importExcelLoading" @click="importExcelVisible = false">Close</el-button>
          <el-button v-if="importExcelLoading" type="danger" plain @click="cancelImportExcel">
            <el-icon>
              <Close />
            </el-icon>&nbsp;Cancel
          </el-button>
          <el-button type="info" plain :loading="templateLoading" :disabled="importExcelLoading"
            @click="downloadExcelTemplate">
            <el-icon>
              <Download />
            </el-icon> Download Template
          </el-button>
          <el-button type="primary" :loading="importExcelLoading" :disabled="importExcelFiles.length === 0 || !isOnline"
            @click="executeImportExcel">
            <el-icon>
              <Upload />
            </el-icon> Start Import<span v-if="importExcelFiles.length > 0">&nbsp;({{ importExcelFiles.length }})</span>
          </el-button>
        </span>
      </template>
    </el-dialog>

    <!-- Active / Pending Import Jobs Drawer (Disabled/Commented per user request) -->
    <!--
    <el-drawer v-if="jobsDrawerMounted" v-model="jobsDrawerVisible" title="Quotation PDF Import Jobs" size="440px"
      direction="rtl">
      <div class="jobs-drawer-content">
        <div class="jobs-drawer-header">
          <span class="text-sm font-semibold">Active & Recent Background Jobs</span>
          <el-button size="small" :icon="Refresh" circle @click="fetchImportJobs" title="Refresh Jobs" />
        </div>

        <div v-if="activeJobs.length === 0" class="no-jobs-empty">
          <el-empty description="No PDF import jobs running currently" :image-size="80" />
        </div>

        <div v-else class="jobs-list">
          <div v-for="job in activeJobs" :key="job.job_id" class="job-card"
            :class="'job-status-' + job.status.toLowerCase()">
            <div class="job-card-top">
              <span class="job-filename">{{ job.filename || 'Quotation.pdf' }}</span>
              <div class="job-top-right">
                <el-tag size="small" :type="getJobTagType(job.status)">
                  {{ job.status }}
                </el-tag>
                <el-button size="small" :icon="Close" circle text class="btn-dismiss-job"
                  @click.stop="removeJob(job.job_id)" title="Hapus / Dismiss Job" />
              </div>
            </div>

            <div class="job-card-step">{{ job.step || 'Processing...' }}</div>

            <el-progress :percentage="job.progress"
              :status="job.status === 'FAILED' ? 'exception' : (job.status === 'COMPLETED' ? 'success' : undefined)"
              :stroke-width="8" />

            <div class="job-card-footer">
              <span class="job-time text-xs text-muted">{{ formatTimeAgo(job.created_at) }}</span>
              <div class="job-actions">
                <el-button v-if="job.status === 'QUEUED' || job.status === 'PROCESSING'" size="small" type="primary"
                  link @click="reconnectJobSSE(job)">
                  Watch Progress
                </el-button>
                <el-button v-else-if="job.status === 'COMPLETED' && job.quotation_id" size="small" type="success" link
                  @click="viewJobQuotation(job.quotation_id)">
                  View Quotation
                </el-button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </el-drawer>
    -->
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onBeforeUnmount, nextTick } from 'vue'
import axios from 'axios'
import BrandLogo from '@/components/BrandLogo.vue'
import { ElMessage, ElMessageBox, ElNotification, type FormInstance, type FormRules } from 'element-plus'
import {
  Search,
  Filter,
  Refresh,
  Plus,
  Edit,
  Delete,
  Document,
  Printer,
  Location,
  Close,
  Check,
  Upload,
  UploadFilled,
  Download,
  Loading,
  ArrowLeft,
  ArrowRight,
  ArrowDown,
  Top,
  Bottom,
  CopyDocument,
  ZoomIn,
  ZoomOut,
  Lock,
  Box,
} from '@element-plus/icons-vue'
import { quotationService } from '@/services/quotation.service'
import { clientService } from '@/services/client.service'
import { commodityService } from '@/services/commodity.service'
import { chargeNameService } from '@/services/chargeName.service'
import { usePermissions } from '@/composables/usePermissions'
import { useResponsive } from '@/composables/useResponsive'
import { useQuerySync } from '@/composables/useQuerySync'
import { useOnline, useIntersectionObserver } from '@vueuse/core'
// import { useAuthStore } from '@/stores/auth'
import type { Quotation, QuotationFilter, QuotationRoute, QuotationImportResult } from '@/types/quotation'
import type { Client, ClientReferenceItem } from '@/types/client'

const { canCreate, canUpdate, canDelete, canImportQuotation, hasPermission, isAdmin } = usePermissions()
const isQuotationAdmin = computed(() => isAdmin.value || hasPermission('quotation:admin'))
const { isMobile, isTabletOrMobile, isDesktop } = useResponsive()
const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()
const isOnline = useOnline()
// const authStore = useAuthStore()


const commodityOptions = ref<string[]>([])
const formCommodities = ref<string[]>([])

const formCommodityOptions = computed(() => {
  const options = new Set<string>(commodityOptions.value)
  if (formCommodities.value && formCommodities.value.length > 0) {
    for (const c of formCommodities.value) {
      if (c && c.trim()) {
        options.add(c.trim())
      }
    }
  }
  return Array.from(options)
})

function splitCommodities(val?: string | string[] | null): string[] {
  if (!val) return []
  if (Array.isArray(val)) {
    return val.map((s) => s.trim()).filter(Boolean)
  }
  return val
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

function handleCommodityChange(vals: string[]) {
  form.commodity = splitCommodities(vals)
}

let commodityLookupAbortController: AbortController | null = null

async function loadCommoditiesList() {
  if (commodityLookupAbortController) {
    commodityLookupAbortController.abort()
  }
  commodityLookupAbortController = new AbortController()
  try {
    const res = await commodityService.list(undefined, commodityLookupAbortController.signal)
    if (res?.data && res.data.length > 0) {
      commodityOptions.value = res.data.map((c) => c.nama)
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && err.name === 'CanceledError')) return
    console.warn('Failed to load commodities from backend:', err)
  }
}

const DEFAULT_CHARGE_NAMES = [
  'Base Charge',
  'Closing Charge',
  'Opening Charge',
  'Insurance Base',
  'Insurance Closing',
  'Insurance Opening',
  'Airfreight',
  'Insurance',
  'Vaulting',
  'Holiday Charge',
  'Additional Charge',
  'Additional Charge 10%',
  'Additional Charge 50%',
  'Additional per kg',
  'ADD COST',
  'Excess Weight Charge',
  'MAWB Fee',
  'DOM TO JKT',
]

const chargeNameOptions = ref<string[]>([...DEFAULT_CHARGE_NAMES])
const chargeNameOptionsSet = computed(() => new Set(chargeNameOptions.value))

function getChargeNameSelectOptions(currentVal?: string): string[] {
  const trimmed = currentVal?.trim()
  if (trimmed && !chargeNameOptionsSet.value.has(trimmed)) {
    return [trimmed, ...chargeNameOptions.value]
  }
  return chargeNameOptions.value
}

let chargeNameLookupAbortController: AbortController | null = null

async function loadChargeNamesList() {
  if (chargeNameLookupAbortController) {
    chargeNameLookupAbortController.abort()
  }
  chargeNameLookupAbortController = new AbortController()
  try {
    const res = await chargeNameService.list(undefined, chargeNameLookupAbortController.signal)
    if (res?.data && res.data.length > 0) {
      chargeNameOptions.value = res.data.map((c) => c.nama)
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && err.name === 'CanceledError')) return
    console.warn('Failed to load charge names from backend:', err)
  }
}

// Table State
const loading = ref(false)
const quotations = ref<Quotation[]>([])
const totalItems = ref(0)
const clientOptions = ref<(Client | ClientReferenceItem)[]>([])
const clientFilterLoading = ref(false)
const clientFilterPage = ref(1)
const clientFilterTotal = ref(0)
const clientFilterSearch = ref('')
const selectedFilterClient = ref<Client | ClientReferenceItem | null>(null)
const totalClientFilterPages = computed(() => Math.max(1, Math.ceil(clientFilterTotal.value / 10)))

const DEFAULT_STATUS_FILTER = ['Issued', 'Accepted']

function parseStatusFromQuery(): string[] {
  const raw = route.query.status
  if (raw === undefined) {
    return [...DEFAULT_STATUS_FILTER]
  }
  const values = Array.isArray(raw) ? raw : [raw]
  const parsed = values
    .flatMap((v) => (typeof v === 'string' ? v.split(',') : []))
    .map((v) => v.trim())
    .filter((v) => v !== '' && v.toLowerCase() !== 'all')
  return parsed
}

function serializeStatusForQuery(statuses?: string | string[]): string {
  const arr = Array.isArray(statuses)
    ? statuses.map((s) => s.trim()).filter(Boolean)
    : typeof statuses === 'string' && statuses.trim()
      ? [statuses.trim()]
      : []
  if (arr.length === 0) return 'all'
  const isDefault =
    arr.length === DEFAULT_STATUS_FILTER.length &&
    DEFAULT_STATUS_FILTER.every((d) => arr.includes(d))
  return isDefault ? '' : arr.join(',')
}

const filter = reactive<QuotationFilter>({
  search: getQueryString('search', ''),
  client_id: getQueryNumber('client_id'),
  shipping_method: getQueryString('shipping_method', ''),
  commodity: getQueryString('commodity', ''),
  status: parseStatusFromQuery(),
  origin_name: getQueryString('origin_name', ''),
  destination_name: getQueryString('destination_name', ''),
  carrier_code: getQueryString('carrier_code', ''),
  page: getQueryNumber('page', 1) || 1,
  limit: getQueryNumber('limit', 10) || 10,
  sort_by: getQueryString('sort_by', 'quotation_id'),
  sort_order: (getQueryString('sort_order', 'desc') as 'asc' | 'desc'),
})

const syncUrl = () => {
  syncQuery(
    {
      search: filter.search,
      client_id: filter.client_id,
      shipping_method: filter.shipping_method,
      commodity: filter.commodity,
      status: serializeStatusForQuery(filter.status),
      origin_name: filter.origin_name,
      destination_name: filter.destination_name,
      carrier_code: filter.carrier_code,
      page: filter.page,
      limit: filter.limit,
      sort_by: filter.sort_by,
      sort_order: filter.sort_order,
    },
    {
      page: 1,
      limit: 10,
      sort_by: 'quotation_id',
      sort_order: 'desc',
    }
  )
}

// Dialog States (Lazy Mounted for LCP/FCP Optimization)
const previewDialogMounted = ref(false)
const previewDialogVisible = ref(false)
const previewItem = ref<Quotation | null>(null)
const previewLoading = ref(false)

const editDialogMounted = ref(false)
const editDialogVisible = ref(false)
const editDialogLoading = ref(false)
const visiblePricingCountMap = ref<Record<string, number>>({})
const isHeaderDropdownOpen = ref(false)
const pricingSentinelStops = new Map<string, () => void>()
let pricingHydrationIdleId: number | null = null
let pricingHydrationRafId: number | null = null
let pricingHydrationDelayId: number | null = null
const isEditing = ref(false)
const editingId = ref<number | null>(null)
const submitLoading = ref(false)
const formRef = ref<FormInstance>()
const selectedClientValue = ref<number | undefined>(undefined)

// Routes Progressive Virtual Chunking & Search State
const visibleRouteCount = ref(15)
const routeSearchQuery = ref('')
let idleRouteTimer: number | null = null
let routeBatchRafId: number | null = null
const isExpandingRoutes = ref(false)
const isCollapsingRoutes = ref(false)
const currentRouteBatchIndex = ref(0)
const routeBatchTargetCount = ref(0)

// PDF Import & Background SSE State (Lazy Mounted) - Disabled per user request
/*
const importPdfMounted = ref(false)
const importPdfVisible = ref(false)
const isImporting = ref(false)
const importProgress = ref(0)
const progressStatus = ref<'success' | 'exception' | ''>('')
const stepDescription = ref('')
const activeJobId = ref('')
const completedQuotationId = ref<number | null>(null)
const importPdfFile = ref<File | null>(null)
const importPdfClientId = ref<number | undefined>(undefined)
*/

// Excel Template, Export & Import State
const templateLoading = ref(false)
const exportingId = ref<number | null>(null)
const importExcelMounted = ref(false)
const importExcelVisible = ref(false)
const importExcelLoading = ref(false)
const importExcelFiles = ref<File[]>([])
let importExcelAbortController: AbortController | null = null
const importExcelResult = ref<QuotationImportResult | null>(null)
const excelUploadRef = ref<{ clearFiles: () => void }>()

// Background Jobs Drawer State (Lazy Mounted) - Disabled per user request
/*
const jobsDrawerMounted = ref(false)
const jobsDrawerVisible = ref(false)
const activeJobs = ref<ImportJobStatus[]>([])
const pendingJobsCount = computed(() =>
  activeJobs.value.filter(
    (j) => j.status === 'QUEUED' || j.status === 'PROCESSING'
  ).length
)
let eventSource: EventSource | null = null
let jobsEventSource: EventSource | null = null
*/

/*
function resolveApiUrl(path: string): string {
  if (path.startsWith('http://') || path.startsWith('https://')) return path
  const base = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/api\/?$/, '')
  return `${base}${path.startsWith('/') ? path : '/' + path}`
}
*/

function scheduleIdle(cb: () => void, timeout = 1500) {
  if (typeof window !== 'undefined' && 'requestIdleCallback' in window) {
    return (window as any).requestIdleCallback(cb, { timeout })
  }
  return setTimeout(cb, 80)
}

function cancelIdle(id: number | null) {
  if (id === null) return
  if (typeof window !== 'undefined' && 'cancelIdleCallback' in window) {
    (window as any).cancelIdleCallback(id)
  } else {
    clearTimeout(id)
  }
}

function scheduleCooperative(cb: () => void): number {
  if (typeof window !== 'undefined' && 'requestIdleCallback' in window) {
    return (window as any).requestIdleCallback(cb, { timeout: 100 })
  }
  return (setTimeout(cb, 20) as unknown as number)
}

function cancelCooperative(id: number | null) {
  if (id === null) return
  if (typeof window !== 'undefined' && 'cancelIdleCallback' in window) {
    (window as any).cancelIdleCallback(id)
  } else {
    clearTimeout(id)
  }
}

function cancelRouteBatch() {
  if (routeBatchRafId !== null) {
    cancelCooperative(routeBatchRafId)
    routeBatchRafId = null
  }
  isExpandingRoutes.value = false
  isCollapsingRoutes.value = false
  currentRouteBatchIndex.value = 0
  routeBatchTargetCount.value = 0
}

function stopRouteBatch() {
  const wasExpanding = isExpandingRoutes.value
  const wasCollapsing = isCollapsingRoutes.value
  cancelRouteBatch()
  if (wasExpanding) {
    ElMessage.info('Expanding routes stopped')
  } else if (wasCollapsing) {
    ElMessage.info('Collapsing routes stopped')
  }
}

function closeAllSSE() {
  cancelIdle(idleRouteTimer)
  idleRouteTimer = null
  cancelRouteBatch()
}

// Background Jobs SSE Monitor (Disabled per user request)
/*
function listenJobsSSE() {
  if (!canImportQuotation.value) return
  if (jobsEventSource) {
    jobsEventSource.close()
    jobsEventSource = null
  }
  const token = authStore.accessToken || ''
  if (!token) return
  const url = resolveApiUrl(`/api/v1/quotations/import-jobs?stream=true&token=${encodeURIComponent(token)}`)
  try {
    jobsEventSource = new EventSource(url)

    jobsEventSource.addEventListener('jobs', (e: MessageEvent) => {
      try {
        const data = JSON.parse(e.data)
        if (Array.isArray(data)) {
          activeJobs.value = data
        }
      } catch (err) {
        console.error('Failed to parse import jobs SSE', err)
      }
    })

    jobsEventSource.onerror = (err) => {
      console.debug('Jobs SSE connection status or reconnecting', err)
      if (jobsEventSource?.readyState === EventSource.CLOSED) {
        if (jobsEventSource) {
          jobsEventSource.close()
          jobsEventSource = null
        }
      }
    }
  } catch (err) {
    console.debug('Failed to initialize Jobs SSE', err)
  }
}

watch(canImportQuotation, (canImport) => {
  if (canImport) {
    scheduleIdle(() => {
      if (!jobsEventSource || jobsEventSource.readyState === EventSource.CLOSED) {
        listenJobsSSE()
      }
    })
  } else {
    if (jobsEventSource) {
      jobsEventSource.close()
      jobsEventSource = null
    }
  }
})

watch(() => authStore.accessToken, (newToken, oldToken) => {
  if (newToken && oldToken && newToken !== oldToken && jobsEventSource) {
    listenJobsSSE()
  }
})
*/

const form = reactive({
  client_id: null as number | null,
  client_name: '',
  quotation_no: '',
  shipping_method: 'Air Domestic',
  commodity: ['Silver'] as string[],
  quotation_validity: '',
  validity_date: null as string | null,
  remark: '',
  status: 'Draft',
  routes: [] as QuotationRoute[],
})

const originalStatus = ref('Draft')

const isDraft = computed(() => !form.status || form.status === 'Draft')
const isIssued = computed(() => form.status === 'Issued')
const isLocked = computed(() => ['Accepted', 'Rejected', 'Expired', 'Archived', 'Archieved'].includes(form.status))
const isExpired = computed(() => form.status === 'Expired')
const isArchived = computed(() => form.status === 'Archived' || form.status === 'Archieved')
const canAddDeleteRouteAndPricing = computed(() => isDraft.value && !isExpired.value && !isArchived.value)

function canDeleteStatus(status?: string): boolean {
  return !status || status === 'Draft'
}

function isStatusLocked(status?: string): boolean {
  if (!status) return false
  return ['Accepted', 'Rejected', 'Expired', 'Archived', 'Archieved'].includes(status)
}

function isArchivedStatus(status?: string): boolean {
  if (!status) return false
  return ['Archived', 'Archieved'].includes(status)
}

const availableStatusOptions = computed(() => {
  if (isQuotationAdmin.value) {
    return [
      { label: 'Draft', value: 'Draft' },
      { label: 'Issued', value: 'Issued' },
      { label: 'Accepted', value: 'Accepted' },
      { label: 'Rejected', value: 'Rejected' },
      { label: 'Expired', value: 'Expired' },
      { label: 'Archived', value: 'Archived' },
    ]
  }
  if (!isEditing.value) {
    return [
      { label: 'Draft', value: 'Draft' },
      { label: 'Issued', value: 'Issued' },
    ]
  }
  const current = originalStatus.value || 'Draft'
  if (current === 'Draft') {
    return [
      { label: 'Draft', value: 'Draft' },
      { label: 'Issued', value: 'Issued' },
    ]
  }
  if (current === 'Issued') {
    return [
      { label: 'Issued', value: 'Issued' },
      { label: 'Accepted', value: 'Accepted' },
      { label: 'Rejected', value: 'Rejected' },
    ]
  }
  if (current === 'Accepted') {
    return [
      { label: 'Accepted', value: 'Accepted' },
      { label: 'Expired', value: 'Expired' },
    ]
  }
  if (current === 'Expired') {
    return [
      { label: 'Expired', value: 'Expired' },
      { label: 'Archived', value: 'Archived' },
    ]
  }
  if (current === 'Rejected') {
    return [{ label: 'Rejected', value: 'Rejected' }]
  }
  return [{ label: current, value: current }]
})

function handleStatusChange(newStatus: string) {
  const todayStr = new Date().toISOString().substring(0, 10)
  if (originalStatus.value === 'Accepted' && (newStatus === 'Draft' || newStatus === 'Issued')) {
    ElMessage.warning('Status diturunkan dari Accepted: Tanggal accepted (accepted_date) akan direset menjadi null.')
  }
  if (newStatus === 'Expired' || newStatus === 'Archived') {
    form.validity_date = todayStr
    ElMessage.info(`Validity date automatically set to today (${todayStr}) upon ${newStatus.toLowerCase()}`)
  }
}

const filteredRoutes = computed(() => {
  if (!routeSearchQuery.value.trim()) {
    return form.routes
  }
  const q = routeSearchQuery.value.trim().toLowerCase()
  return form.routes.filter(
    (r) =>
      (r.route_name || '').toLowerCase().includes(q) ||
      (r.carrier_code || '').toLowerCase().includes(q) ||
      (r.origin || r.origin_name || '').toLowerCase().includes(q) ||
      (r.destination || r.destination_name || '').toLowerCase().includes(q) ||
      (r.origin_post_code || '').toLowerCase().includes(q) ||
      (r.dest_post_code || '').toLowerCase().includes(q)
  )
})

const displayedRoutes = computed(() => {
  return filteredRoutes.value.slice(0, visibleRouteCount.value)
})

function getRouteIndex(r: QuotationRoute) {
  const idx = form.routes.findIndex((item) => item === r || (item._uid && item._uid === r._uid))
  return idx !== -1 ? idx : 0
}

function loadMoreRoutesManual() {
  visibleRouteCount.value = Math.min(filteredRoutes.value.length, visibleRouteCount.value + 25)
}

function showAllRoutesManual() {
  visibleRouteCount.value = filteredRoutes.value.length
}

function getVisiblePricingItems(r: QuotationRoute) {
  const items = r.pricing_items || []
  const uid = r._uid || ''
  const limit = visiblePricingCountMap.value[uid]
  if (limit === undefined || limit >= items.length) {
    return items
  }
  return items.slice(0, limit)
}

function handleHeaderDropdownVisibleChange(visible: boolean) {
  isHeaderDropdownOpen.value = visible
  if (!visible && editDialogVisible.value && editDialogLoading.value) {
    scheduleNextPricingChunk()
  }
}

function clearPricingSentinels() {
  for (const stop of pricingSentinelStops.values()) {
    stop()
  }
  pricingSentinelStops.clear()
}

function setPricingSentinelRef(uid: string | undefined, el: unknown) {
  if (!uid) return
  const prevStop = pricingSentinelStops.get(uid)
  if (prevStop) {
    prevStop()
    pricingSentinelStops.delete(uid)
  }
  if (!(el instanceof HTMLElement)) return

  const { stop } = useIntersectionObserver(
    el,
    (entries) => {
      const entry = entries[0]
      if (!entry?.isIntersecting || !editDialogVisible.value) return
      const routeObj = displayedRoutes.value.find((item) => item._uid === uid)
      if (!routeObj || routeObj.collapsed) return
      const total = (routeObj.pricing_items || []).length
      const current = visiblePricingCountMap.value[uid] ?? total
      if (current >= total) return

      window.requestAnimationFrame(() => {
        if (!editDialogVisible.value) return
        const latest = visiblePricingCountMap.value[uid] ?? total
        visiblePricingCountMap.value[uid] = Math.min(total, latest + 8)
        if (!hasPendingPricingHydration()) {
          editDialogLoading.value = false
          cancelPricingHydration()
        }
      })
    },
    { threshold: 0.05 }
  )
  pricingSentinelStops.set(uid, stop)
}

function hasPendingPricingHydration(): boolean {
  for (const r of displayedRoutes.value) {
    if (r.collapsed) continue
    const uid = r._uid || ''
    const total = (r.pricing_items || []).length
    const current = visiblePricingCountMap.value[uid]
    if (current !== undefined && current < total) {
      return true
    }
  }
  return false
}

function cancelPricingHydration() {
  if (pricingHydrationDelayId !== null) {
    clearTimeout(pricingHydrationDelayId)
    pricingHydrationDelayId = null
  }
  if (pricingHydrationIdleId !== null) {
    cancelIdle(pricingHydrationIdleId)
    pricingHydrationIdleId = null
  }
  if (pricingHydrationRafId !== null && typeof window !== 'undefined') {
    window.cancelAnimationFrame(pricingHydrationRafId)
    pricingHydrationRafId = null
  }
}

function scheduleNextPricingChunk() {
  cancelPricingHydration()
  if (!editDialogVisible.value || isHeaderDropdownOpen.value) return
  if (!hasPendingPricingHydration()) {
    editDialogLoading.value = false
    return
  }

  const runChunk = () => {
    pricingHydrationIdleId = null
    if (!editDialogVisible.value || isHeaderDropdownOpen.value) return

    const sched = (navigator as unknown as { scheduling?: { isInputPending?: () => boolean } }).scheduling
    if (sched?.isInputPending?.()) {
      pricingHydrationDelayId = window.setTimeout(scheduleNextPricingChunk, 80)
      return
    }

    pricingHydrationRafId = window.requestAnimationFrame(() => {
      pricingHydrationRafId = null
      if (!editDialogVisible.value || isHeaderDropdownOpen.value) return

      const PRICING_CHUNK_SIZE = 2
      let hasMore = false
      for (const r of displayedRoutes.value) {
        if (r.collapsed) continue
        const uid = r._uid || ''
        const total = (r.pricing_items || []).length
        const current = visiblePricingCountMap.value[uid]
        if (current !== undefined && current < total) {
          visiblePricingCountMap.value[uid] = Math.min(total, current + PRICING_CHUNK_SIZE)
          if (visiblePricingCountMap.value[uid] < total) {
            hasMore = true
          }
          break
        }
      }

      if (hasMore || hasPendingPricingHydration()) {
        pricingHydrationIdleId = scheduleIdle(runChunk, 120)
      } else {
        editDialogLoading.value = false
      }
    })
  }

  pricingHydrationDelayId = window.setTimeout(() => {
    pricingHydrationIdleId = scheduleIdle(runChunk, 120)
  }, 40)
}

function scheduleIdleProgressiveRoutes() {
  cancelIdle(idleRouteTimer)
  idleRouteTimer = null

  const step = () => {
    if (!editDialogVisible.value) return
    if (visibleRouteCount.value < form.routes.length) {
      visibleRouteCount.value = Math.min(form.routes.length, visibleRouteCount.value + 20)
      if (visibleRouteCount.value < form.routes.length) {
        idleRouteTimer = scheduleIdle(step, 800)
      }
    }
  }

  idleRouteTimer = scheduleIdle(step, 300)
}

const formRules: FormRules = {
  quotation_no: [
    {
      validator: (_rule, value, callback) => {
        if (editingId.value && !value) {
          callback(new Error('Quotation number is required'))
        } else {
          callback()
        }
      },
      trigger: 'blur',
    },
  ],
  client_name: [{ required: true, message: 'Client name is required', trigger: 'blur' }],
  shipping_method: [{ required: true, message: 'Shipping method is required', trigger: 'change' }],
  commodity: [
    {
      validator: (_rule, _value, callback) => {
        if (!formCommodities.value || formCommodities.value.length === 0) {
          callback(new Error('Commodity is required'))
        } else {
          callback()
        }
      },
      trigger: 'change',
    },
  ],
}

let currentAbortController: AbortController | null = null
let clientLookupAbortController: AbortController | null = null
// let jobsAbortController: AbortController | null = null

onMounted(() => {
  window.addEventListener('beforeunload', closeAllSSE)
  loadQuotations()

  // Defer non-critical client list, commodity list, and dialog pre-warming to idle time
  scheduleIdle(() => {
    loadClientsList()
    loadCommoditiesList()
    loadChargeNamesList()
    // Pre-warm dialog components during idle time so first open has zero compile lag
    editDialogMounted.value = true
    previewDialogMounted.value = true
  }, 400)
})

onBeforeUnmount(() => {
  if (docResizeObserver) {
    docResizeObserver.disconnect()
    docResizeObserver = null
  }
  closeAllSSE()
  window.removeEventListener('beforeunload', closeAllSSE)
  if (currentAbortController) currentAbortController.abort()
  if (clientLookupAbortController) clientLookupAbortController.abort()
  // if (jobsAbortController) jobsAbortController.abort()
  if (commodityLookupAbortController) commodityLookupAbortController.abort()
  if (chargeNameLookupAbortController) chargeNameLookupAbortController.abort()
})

async function loadClientsList(page = 1, search = '') {
  if (clientLookupAbortController) {
    clientLookupAbortController.abort()
  }
  clientLookupAbortController = new AbortController()
  const controller = clientLookupAbortController
  clientFilterLoading.value = true
  try {
    const res = await clientService.listReference({ nama: search, page, limit: 10 }, controller.signal)
    if (res.data) {
      let items: (Client | ClientReferenceItem)[] = res.data
      clientFilterPage.value = res.pagination?.page ?? page
      clientFilterTotal.value = res.pagination?.total ?? items.length
      clientFilterSearch.value = search
      if (selectedFilterClient.value && !items.some((c) => c.client_id === selectedFilterClient.value?.client_id)) {
        items = [selectedFilterClient.value, ...items]
      }
      if (editDialogVisible.value && form.client_id && form.client_name && !items.some((c) => c.client_id === form.client_id)) {
        items = [
          {
            client_id: form.client_id,
            nama: form.client_name,
            kurs: 'kmk',
          },
          ...items,
        ]
      }
      clientOptions.value = items

      if (filter.client_id && !clientOptions.value.some((c) => c.client_id === filter.client_id)) {
        try {
          const cRes = await clientService.listReference({ client_id: filter.client_id }, controller.signal)
          const cData = cRes.data?.[0]
          if (cData && !clientOptions.value.some((c) => c.client_id === cData.client_id)) {
            selectedFilterClient.value = cData
            clientOptions.value = [cData, ...clientOptions.value]
          }
        } catch {
          // ignore
        }
      }
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    // Non-critical background fetch
  } finally {
    if (clientLookupAbortController === controller) {
      clientFilterLoading.value = false
    }
  }
}

function handleClientFilterSearch(query: string) {
  loadClientsList(1, query)
}

function handleClientFilterClear() {
  selectedFilterClient.value = null
  filter.client_id = undefined
  loadClientsList(1, '')
  handleSearch()
}

function prevClientFilterPage() {
  if (clientFilterPage.value > 1) {
    loadClientsList(clientFilterPage.value - 1, clientFilterSearch.value)
  }
}

function nextClientFilterPage() {
  if (clientFilterPage.value < totalClientFilterPages.value) {
    loadClientsList(clientFilterPage.value + 1, clientFilterSearch.value)
  }
}

function handleClientFilterChange(val?: number) {
  if (!val) {
    selectedFilterClient.value = null
  } else {
    const match = clientOptions.value.find((c) => c.client_id === val)
    if (match) {
      selectedFilterClient.value = match
    }
  }
  handleSearch()
}

async function loadQuotations() {
  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController
  loading.value = true
  try {
    const res = await quotationService.list(filter, controller.signal)
    if (res.data) {
      quotations.value = (Array.isArray(res.data) ? res.data : (res.data as any).items || (res.data as any).data) || []
      totalItems.value = res.pagination?.total ?? (res.data as any)?.total ?? 0
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    const msg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message || 'Failed to load quotations'
    ElMessage.error(msg)
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

function handleSearch() {
  filter.page = 1
  syncUrl()
  loadQuotations()
}

function resetFilter() {
  filter.search = ''
  filter.client_id = undefined
  filter.shipping_method = ''
  filter.commodity = ''
  filter.status = [...DEFAULT_STATUS_FILTER]
  filter.origin_name = ''
  filter.destination_name = ''
  filter.carrier_code = ''
  filter.page = 1
  filter.limit = 10
  filter.sort_by = 'quotation_id'
  filter.sort_order = 'desc'
  selectedFilterClient.value = null
  syncUrl()
  loadQuotations()
}

const paginationLayout = computed(() => {
  const isSingle = totalItems.value <= (filter.limit || 10)
  if (isSingle) {
    return isMobile.value ? '' : 'sizes'
  }
  return isMobile.value ? 'prev, pager, next' : (isDesktop.value ? 'sizes, prev, pager, next, jumper' : 'sizes, prev, pager, next')
})

function handlePageChange(newPage: number) {
  filter.page = newPage
  syncUrl()
  loadQuotations()
}

function handleSizeChange(newLimit: number) {
  filter.limit = newLimit
  filter.page = 1
  syncUrl()
  loadQuotations()
}

watch(
  () => [
    route.query.search,
    route.query.client_id,
    route.query.shipping_method,
    route.query.commodity,
    route.query.status,
    route.query.page,
    route.query.limit,
    route.query.sort_by,
    route.query.sort_order,
  ],
  () => {
    const s = getQueryString('search', '')
    const cId = getQueryNumber('client_id')
    const sm = getQueryString('shipping_method', '')
    const comm = getQueryString('commodity', '')
    const st = parseStatusFromQuery()
    const currentSt = Array.isArray(filter.status) ? filter.status : (filter.status ? [filter.status] : [])
    const stChanged =
      currentSt.length !== st.length ||
      currentSt.some((v, idx) => v !== st[idx])
    const p = getQueryNumber('page', 1) || 1
    const l = getQueryNumber('limit', 10) || 10
    const sb = getQueryString('sort_by', 'quotation_id')
    const so = (getQueryString('sort_order', 'desc') as 'asc' | 'desc')

    if (
      filter.search !== s ||
      filter.client_id !== cId ||
      filter.shipping_method !== sm ||
      filter.commodity !== comm ||
      stChanged ||
      filter.page !== p ||
      filter.limit !== l ||
      filter.sort_by !== sb ||
      filter.sort_order !== so
    ) {
      filter.search = s
      filter.client_id = cId
      filter.shipping_method = sm
      filter.commodity = comm
      filter.status = st
      filter.page = p
      filter.limit = l
      filter.sort_by = sb
      filter.sort_order = so
      loadQuotations()
    }
  }
)

// Document Preview Mobile & Tablet CSS Transform Scaling
const docViewportRef = ref<HTMLElement | null>(null)
const docContainerRef = ref<HTMLElement | null>(null)
const BASE_DOC_WIDTH = 800
const autoScale = ref(1)
const manualScale = ref<number | null>(null)
const docHeight = ref(0)
let docResizeObserver: ResizeObserver | null = null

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
    '--doc-scale': `${s}`,
  }
})

watch([isMobile, isTabletOrMobile], () => {
  if (previewDialogVisible.value) {
    nextTick(() => {
      calculateDocScale()
    })
  }
})

async function openPreviewDialog(row: Quotation) {
  previewDialogMounted.value = true
  previewItem.value = { ...row }
  requestAnimationFrame(() => {
    previewDialogVisible.value = true
  })
  if (row.quotation_id) {
    previewLoading.value = true
    try {
      const res = await quotationService.get(row.quotation_id)
      if (res.data && previewItem.value?.quotation_id === row.quotation_id) {
        previewItem.value = res.data
      }
    } catch (err: any) {
      ElMessage.error(err.response?.data?.message || 'Failed to load quotation details')
    } finally {
      previewLoading.value = false
      nextTick(() => {
        calculateDocScale()
      })
    }
  }
}

// PDF Handlers (Disabled per user request)
/*
function openImportPdfDialog() {
  if (!canImportQuotation.value) return
  importPdfMounted.value = true
  importPdfFile.value = null
  importPdfClientId.value = undefined
  isImporting.value = false
  importProgress.value = 0
  progressStatus.value = ''
  stepDescription.value = ''
  completedQuotationId.value = null
  requestAnimationFrame(() => {
    importPdfVisible.value = true
  })
}

function handlePdfFileChange(uploadFile: { raw?: File }) {
  if (uploadFile && uploadFile.raw) {
    importPdfFile.value = uploadFile.raw
  }
}
*/

// Excel Handlers
function downloadBlob(blob: Blob, filename: string) {
  const url = window.URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.setAttribute('download', filename)
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  window.URL.revokeObjectURL(url)
}

async function downloadExcelTemplate() {
  templateLoading.value = true
  try {
    const blob = await quotationService.downloadTemplate()
    downloadBlob(blob, 'quotation_template.xlsx')
    ElMessage.success('Template Excel quotation berhasil diunduh')
  } catch {
    ElMessage.error('Gagal mengunduh template Excel quotation')
  } finally {
    templateLoading.value = false
  }
}

async function handleExportExcel(item: Quotation) {
  const qId = item.quotation_id || item.id
  if (!qId) return
  exportingId.value = qId
  try {
    const blob = await quotationService.exportExcel(qId)
    const sanitizedNo = (item.quotation_no || `quotation_${qId}`).replace(/[/\\?%*:|"<>]/g, '_')
    downloadBlob(blob, `Quotation_${sanitizedNo}.xlsx`)
    ElMessage.success(`Quotation ${item.quotation_no} berhasil diexport ke Excel`)
  } catch {
    ElMessage.error(`Gagal mengexport quotation ${item.quotation_no}`)
  } finally {
    exportingId.value = null
  }
}

async function handleExportExcelById(id: number) {
  const item = quotations.value.find((q) => q.quotation_id === id || q.id === id) || ({
    quotation_id: id,
    quotation_no: form.quotation_no || `quotation_${id}`,
    client_name: '',
    shipping_method: '',
    commodity: [],
    status: 'Draft',
    created_at: '',
    updated_at: '',
  } as Quotation)
  await handleExportExcel(item)
}

function resetImportExcelState() {
  if (importExcelAbortController) {
    importExcelAbortController.abort()
    importExcelAbortController = null
  }
  importExcelFiles.value = []
  importExcelResult.value = null
  excelUploadRef.value?.clearFiles()
}

function handleImportExcelClosed() {
  resetImportExcelState()
}

function cancelImportExcel() {
  if (importExcelAbortController) {
    importExcelAbortController.abort()
    importExcelAbortController = null
    importExcelLoading.value = false
    ElMessage.info('Proses import Excel dibatalkan')
  }
}

function openImportExcelDialog() {
  if (!canImportQuotation.value) return
  importExcelMounted.value = true
  resetImportExcelState()
  requestAnimationFrame(() => {
    importExcelVisible.value = true
  })
}

function handleExcelExceed() {
  ElMessage.warning('Maksimal 3 file Excel yang dapat diupload sekaligus')
}

function handleExcelFileChange(_uploadFile: { raw?: File }, uploadFiles: Array<{ raw?: File }>) {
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
      const ext = f.raw.name.toLowerCase()
      if (!ext.endsWith('.xlsx') && !ext.endsWith('.xls')) {
        ElMessage.warning(`File '${f.raw.name}' bukan format Excel yang didukung (.xlsx, .xls)`)
        continue
      }
      validFiles.push(f.raw)
    }
  }
  importExcelFiles.value = validFiles
}

function handleExcelFileRemove(_uploadFile: unknown, uploadFiles: Array<{ raw?: File }>) {
  importExcelFiles.value = uploadFiles.map((f) => f.raw).filter(Boolean) as File[]
}

async function executeImportExcel() {
  if (importExcelFiles.value.length === 0) {
    ElMessage.warning('Silakan pilih minimal 1 file Excel (.xlsx atau .xls) untuk diimport')
    return
  }
  if (importExcelFiles.value.length > 3) {
    ElMessage.warning('Maksimal 3 file Excel yang dapat diupload sekaligus')
    return
  }

  importExcelLoading.value = true
  importExcelAbortController = new AbortController()

  try {
    const res = await quotationService.importExcel(importExcelFiles.value, importExcelAbortController.signal)
    if (res.data) {
      // Requirement: kalau sudah sukses upload excel import, harusnya dialognya menutup dan direset
      importExcelVisible.value = false
      resetImportExcelState()
      loadQuotations()

      const warnings = res.data.warnings || []
      if (warnings.length > 0) {
        const warningItems = warnings
          .map((w: any) => {
            const rowInfo = `Baris ${w.row}`
            const quoInfo = w.quotation_no ? ` [${w.quotation_no}]` : ''
            return `<li style="margin-bottom: 6px;"><strong>${rowInfo}${quoInfo}:</strong> ${w.warning}</li>`
          })
          .join('')

        ElNotification({
          title: `Import Berhasil (${warnings.length} Catatan/Peringatan)`,
          dangerouslyUseHTMLString: true,
          message: `<div style="max-height: 280px; overflow-y: auto; font-size: 12.5px; line-height: 1.6;"><ul style="margin: 0; padding-left: 18px;">${warningItems}</ul></div>`,
          type: 'warning',
          duration: 15000,
        })
      } else {
        ElMessage.success(res.message || 'Quotation berhasil diimport dari Excel')
      }
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err as any)?.name === 'CanceledError') {
      ElMessage.info('Import Excel dibatalkan')
      return
    }
    let errorMsg = 'Import Excel gagal'
    if (axios.isAxiosError(err)) {
      if (err.response?.status === 413 || (typeof err.response?.data === 'string' && err.response.data.includes('Request Entity Too Large'))) {
        errorMsg = 'Gateway Error: Request Entity Too Large (maksimal 20MB per file)'
      } else if (err.response?.data?.errors) {
        const detail = typeof err.response.data.errors === 'string' ? err.response.data.errors : JSON.stringify(err.response.data.errors)
        errorMsg = `${err.response.data.message || 'Import gagal'}: ${detail}`
      } else if (err.response?.data?.message) {
        errorMsg = err.response.data.message
      }
    } else {
      const resp = (err as { response?: { status?: number; data?: { message?: string; errors?: any } | string } })?.response
      if (resp?.status === 413 || (typeof resp?.data === 'string' && resp.data.includes('Request Entity Too Large'))) {
        errorMsg = 'Gateway Error: Request Entity Too Large (maksimal 20MB per file)'
      } else if (typeof resp?.data === 'object' && resp?.data) {
        if (resp.data.errors) {
          const detail = typeof resp.data.errors === 'string' ? resp.data.errors : JSON.stringify(resp.data.errors)
          errorMsg = `${resp.data.message || 'Import gagal'}: ${detail}`
        } else if (resp.data.message) {
          errorMsg = resp.data.message
        }
      }
    }
    if (errorMsg.includes('format Excel ditolak') || errorMsg.includes('Bukan format Template Quotation')) {
      ElMessageBox.alert(errorMsg, 'Format Template Ditolak', {
        confirmButtonText: 'Tutup',
        type: 'error',
      })
    } else {
      ElMessage.error(errorMsg)
    }
  } finally {
    importExcelLoading.value = false
    importExcelAbortController = null
  }
}

/*
function openJobsDrawer() {
  if (!canImportQuotation.value) return
  jobsDrawerMounted.value = true
  requestAnimationFrame(() => {
    jobsDrawerVisible.value = true
  })
  if (!jobsEventSource || jobsEventSource.readyState === EventSource.CLOSED) {
    listenJobsSSE()
  } else {
    fetchImportJobs()
  }
}

async function fetchImportJobs() {
  if (jobsAbortController) {
    jobsAbortController.abort()
  }
  jobsAbortController = new AbortController()
  const controller = jobsAbortController
  try {
    const res = await quotationService.listImportJobs(controller.signal)
    if (res.data) {
      activeJobs.value = res.data
    }
  } catch (err) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    console.error('Failed to fetch import jobs', err)
  }
}

function listenSSEProgress(url: string, jobId: string) {
  if (eventSource) {
    eventSource.close()
    eventSource = null
  }
  activeJobId.value = jobId
  isImporting.value = true
  const token = authStore.accessToken || ''
  const fullUrl = resolveApiUrl(`${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(token)}`)
  eventSource = new EventSource(fullUrl)

  eventSource.addEventListener('progress', (e: MessageEvent) => {
    try {
      const data = JSON.parse(e.data)
      importProgress.value = data.progress || 0
      stepDescription.value = data.step || 'Processing...'
    } catch { }
  })

  eventSource.addEventListener('complete', (e: MessageEvent) => {
    try {
      const data = JSON.parse(e.data)
      importProgress.value = 100
      progressStatus.value = 'success'
      stepDescription.value = data.step || 'Quotation imported successfully!'
      if (data.quotation_id) {
        completedQuotationId.value = data.quotation_id
      }
      ElNotification({
        title: 'Import Successful',
        message: 'Quotation has been extracted and saved to the database',
        type: 'success',
      })
      if (eventSource) {
        eventSource.close()
        eventSource = null
      }
      loadQuotations()
      fetchImportJobs()
    } catch { }
  })

  eventSource.addEventListener('error', (e: any) => {
    try {
      if (e.data) {
        const data = JSON.parse(e.data)
        stepDescription.value = data.error || data.step || 'Extraction error'
      } else {
        stepDescription.value = 'An error occurred during extraction'
      }
    } catch {
      stepDescription.value = 'An error occurred during extraction'
    }
    progressStatus.value = 'exception'
    ElMessage.error('PDF extraction failed')
    if (eventSource) {
      eventSource.close()
      eventSource = null
    }
    fetchImportJobs()
  })
}

async function handleImportPdfSubmit() {
  if (!importPdfFile.value) {
    ElMessage.warning('Please select a PDF file first')
    return
  }
  isImporting.value = true
  importProgress.value = 5
  progressStatus.value = ''
  stepDescription.value = 'Uploading PDF and queuing extraction...'
  completedQuotationId.value = null

  try {
    const res = await quotationService.startImportPdf(importPdfFile.value, importPdfClientId.value)
    activeJobId.value = res.job_id
    listenSSEProgress(res.sse_url, res.job_id)
    fetchImportJobs()
  } catch (error: any) {
    isImporting.value = false
    const errMsg = error.response?.data?.errors?.file?.[0] || error.response?.data?.message || 'Failed to start PDF import'
    ElMessage.error(errMsg)
  }
}

function reconnectJobSSE(job: ImportJobStatus) {
  jobsDrawerVisible.value = false
  importPdfVisible.value = true
  isImporting.value = true
  importProgress.value = job.progress
  stepDescription.value = job.step || 'Tracking import progress...'
  progressStatus.value = job.status === 'FAILED' ? 'exception' : (job.status === 'COMPLETED' ? 'success' : '')
  activeJobId.value = job.job_id
  const sseUrl = `/api/v1/quotations/import-progress/${job.job_id}`
  listenSSEProgress(sseUrl, job.job_id)
}

async function viewJobQuotation(id: number) {
  jobsDrawerVisible.value = false
  try {
    const res = await quotationService.get(id)
    if (res.data) {
      openPreviewDialog(res.data)
    }
  } catch {
    ElMessage.error('Failed to load quotation preview')
  }
}

async function removeJob(jobId: string) {
  try {
    await quotationService.deleteImportJob(jobId)
    activeJobs.value = activeJobs.value.filter(j => j.job_id !== jobId)
    ElMessage.success('Job berhasil dihapus dari daftar')
  } catch {
    ElMessage.error('Gagal menghapus job')
  }
}

function handleImportCompleteClose() {
  importPdfVisible.value = false
  isImporting.value = false
  if (completedQuotationId.value) {
    viewJobQuotation(completedQuotationId.value)
  }
}

function getJobTagType(status: string): string {
  switch (status?.toUpperCase()) {
    case 'COMPLETED':
      return 'success'
    case 'PROCESSING':
      return 'primary'
    case 'QUEUED':
      return 'warning'
    case 'FAILED':
      return 'danger'
    default:
      return 'info'
  }
}

function formatTimeAgo(dateStr?: string): string {
  if (!dateStr) return '-'
  try {
    const d = new Date(dateStr)
    const diffSec = Math.floor((Date.now() - d.getTime()) / 1000)
    if (diffSec < 60) return `${diffSec}s ago`
    const diffMin = Math.floor(diffSec / 60)
    if (diffMin < 60) return `${diffMin}m ago`
    return d.toLocaleTimeString()
  } catch {
    return dateStr
  }
}
*/

function handleClientSelectChange(clientId?: number | null) {
  if (!clientId) {
    form.client_id = null
    return
  }
  const match = clientOptions.value.find((c) => c.client_id === clientId)
  if (match) {
    form.client_id = match.client_id
    form.client_name = match.nama
  }
}

function openCreateDialog() {
  isEditing.value = false
  editDialogLoading.value = false
  editingId.value = null
  editDialogMounted.value = true
  selectedClientValue.value = undefined
  form.client_id = null
  form.client_name = ''
  form.quotation_no = ''
  form.shipping_method = 'Air Domestic'
  formCommodities.value = ['Silver']
  form.commodity = ['Silver']
  form.quotation_validity = '30 Days from issuance'
  form.validity_date = null
  form.remark = ''
  form.status = 'Draft'
  originalStatus.value = 'Draft'
  visibleRouteCount.value = 15
  routeSearchQuery.value = ''

  // Pre-fill a default route with common pricing brackets
  form.routes = [
    {
      _uid: generateUid(),
      collapsed: false,
      route_name: 'Shipment by Air (Seaplane + Garuda)',
      carrier_code: 'GA',
      route_type: 'domestic',
      origin_name: 'Benete',
      destination_name: 'Jakarta',
      sort_order: 1,
      pricing_items: [
        {
          _uid: generateUid(),
          charge_name: 'Base price',
          min_value_tier: null,
          max_value_tier: null,
          rate_amount: 3000,
          charge_denom: 'USD',
          charge_matrix: 'per_shipment',
          sort_order: 1,
          is_include_vat: null,
        },
        {
          _uid: generateUid(),
          charge_name: 'Airfreight',
          min_value_tier: null,
          max_value_tier: null,
          rate_amount: 10.55,
          charge_denom: 'USD',
          charge_matrix: 'per_kg',
          sort_order: 2,
          is_include_vat: null,
        },
        {
          _uid: generateUid(),
          charge_name: 'Insurance',
          min_value_tier: null,
          max_value_tier: null,
          rate_amount: 0.01,
          charge_denom: 'Percent',
          charge_matrix: 'per_value',
          sort_order: 3,
          is_include_vat: null,
        },
        {
          _uid: generateUid(),
          charge_name: 'Vaulting',
          min_value_tier: null,
          max_value_tier: null,
          rate_amount: 64.65,
          charge_denom: 'USD',
          charge_matrix: 'per_night',
          sort_order: 4,
          is_include_vat: null,
        },
        {
          _uid: generateUid(),
          charge_name: 'Additional Charge',
          min_value_tier: null,
          max_value_tier: null,
          rate_amount: 500,
          charge_denom: 'USD',
          charge_matrix: 'per_shipment',
          sort_order: 5,
          is_include_vat: null,
        },
      ],
    },
  ]

  requestAnimationFrame(() => {
    editDialogVisible.value = true
  })
}

async function openEditDialog(row: Quotation) {
  isEditing.value = true
  editingId.value = row.quotation_id
  editDialogMounted.value = true

  selectedClientValue.value = row.client_id || undefined
  form.client_id = row.client_id || null
  form.client_name = row.client_name || ''

  if (row.client_id && row.client_name) {
    if (!clientOptions.value.some((c) => c.client_id === row.client_id)) {
      clientOptions.value = [
        {
          client_id: row.client_id,
          nama: row.client_name,
          npwp: '',
          kurs: 'kmk',
          alamat: '',
          weight_type: 'net',
          created_at: '',
          updated_at: '',
        },
        ...clientOptions.value,
      ]
    }
  }
  form.quotation_no = row.quotation_no || ''
  form.shipping_method = row.shipping_method || ''
  formCommodities.value = splitCommodities(row.commodity)
  form.commodity = [...formCommodities.value]
  form.quotation_validity = row.quotation_validity || ''
  form.validity_date = row.validity_date ? row.validity_date.substring(0, 10) : null
  form.remark = row.remark || ''
  form.status = row.status || 'Draft'
  originalStatus.value = row.status || 'Draft'
  form.routes = []
  visibleRouteCount.value = 15
  routeSearchQuery.value = ''

  requestAnimationFrame(() => {
    editDialogVisible.value = true
  })

  if (row.quotation_id) {
    editDialogLoading.value = true
    cancelPricingHydration()
    clearPricingSentinels()
    visiblePricingCountMap.value = {}
    let isHydratingInBackground = false
    try {
      const res = await quotationService.get(row.quotation_id)
      if (res.data && editingId.value === row.quotation_id) {
        const detail = res.data
        selectedClientValue.value = detail.client_id || undefined
        form.client_id = detail.client_id || null
        form.client_name = detail.client_name || ''
        if (detail.client_id && detail.client_name && !clientOptions.value.some((c) => c.client_id === detail.client_id)) {
          clientOptions.value = [
            {
              client_id: detail.client_id,
              nama: detail.client_name,
              npwp: '',
              kurs: 'kmk',
              alamat: '',
              weight_type: 'net',
              created_at: '',
              updated_at: '',
            },
            ...clientOptions.value,
          ]
        }
        form.quotation_no = detail.quotation_no || ''
        form.shipping_method = detail.shipping_method || ''
        formCommodities.value = splitCommodities(detail.commodity)
        form.commodity = [...formCommodities.value]
        form.quotation_validity = detail.quotation_validity || ''
        form.validity_date = detail.validity_date ? detail.validity_date.substring(0, 10) : null
        form.remark = detail.remark || ''
        form.status = detail.status || 'Draft'
        originalStatus.value = detail.status || 'Draft'
        if (detail.routes && detail.routes.length > 0) {
          const autoCollapse = detail.routes.length > 3
          const initialPricingLimits: Record<string, number> = {}
          const INITIAL_PRICING_BATCH = 5
          const loadedRoutes = detail.routes.map((r, idx) => {
            const uid = generateUid()
            const collapsed = autoCollapse ? idx > 0 : false
            const items = (r.pricing_items || []).map((pi) => ({
              ...pi,
              is_include_vat: (pi.is_include_vat as any) === true ? '1_1' : ((pi.is_include_vat as any) === false ? null : pi.is_include_vat || null),
              charge_denom: pi.charge_denom || 'USD',
              charge_matrix: pi.charge_matrix || 'per_shipment',
              _uid: generateUid(),
            }))
            if (!collapsed && items.length > INITIAL_PRICING_BATCH) {
              initialPricingLimits[uid] = INITIAL_PRICING_BATCH
              isHydratingInBackground = true
            }
            return {
              ...r,
              origin: (r.origin_post_code || r.origin_name || '').trim(),
              destination: (r.dest_post_code || r.destination_name || '').trim(),
              _uid: uid,
              collapsed,
              pricing_items: items,
            }
          })
          visiblePricingCountMap.value = initialPricingLimits
          form.routes = loadedRoutes
          visibleRouteCount.value = Math.min(loadedRoutes.length, 15)
          scheduleIdleProgressiveRoutes()
          if (isHydratingInBackground) {
            pricingHydrationDelayId = window.setTimeout(scheduleNextPricingChunk, 250)
          }
        } else {
          form.routes = []
        }
      }
    } catch (err: any) {
      ElMessage.error(err.response?.data?.message || 'Failed to load quotation details')
    } finally {
      if (!isHydratingInBackground) {
        editDialogLoading.value = false
      }
    }
  }
}

function handleEditDialogClosed() {
  formRef.value?.clearValidate()
  cancelIdle(idleRouteTimer)
  idleRouteTimer = null
  cancelRouteBatch()
  cancelPricingHydration()
  clearPricingSentinels()
  isHeaderDropdownOpen.value = false
  editDialogLoading.value = false
  visiblePricingCountMap.value = {}
  scheduleIdle(() => {
    if (!editDialogVisible.value) {
      form.routes = []
      visibleRouteCount.value = 15
      routeSearchQuery.value = ''
    }
  })
}

let nextUid = 1
function generateUid() {
  return `uid_${Date.now()}_${nextUid++}`
}

function expandAllRoutes() {
  cancelIdle(idleRouteTimer)
  idleRouteTimer = null
  cancelRouteBatch()

  const routes = form.routes
  const total = routes.length
  if (total === 0) return

  // Fast path if already expanded
  if (routes.every((r) => !r.collapsed)) {
    return
  }

  // Instantly mark all non-displayed routes in data as collapsed = false.
  // Because they are not currently in displayedRoutes, mutating data takes ~0.01ms with ZERO DOM rendering.
  // When the user later loads more routes, they will naturally be expanded.
  const displayedCount = displayedRoutes.value.length
  for (let i = displayedCount; i < total; i++) {
    if (routes[i]) {
      routes[i].collapsed = false
    }
  }

  // Small displayed list (<= 2 routes): expand immediately without scheduling overhead
  if (displayedCount <= 2) {
    for (let i = 0; i < displayedCount; i++) {
      if (routes[i]) routes[i].collapsed = false
    }
    return
  }

  // Cooperative progressive batching:
  // Expanding routes mounts multiple nested pricing items and Element Plus components.
  // Batch size = 2 with requestIdleCallback cooperative scheduling guarantees that:
  // 1) Each tick only mounts ~10 pricing items (<15ms work).
  // 2) The browser yields execution and only runs the next chunk when idle, keeping CPU low and avoiding browser lag.
  isExpandingRoutes.value = true
  currentRouteBatchIndex.value = 0
  routeBatchTargetCount.value = displayedCount
  let currentIndex = 0
  const BATCH_SIZE = 2

  const processChunk = () => {
    if (!editDialogVisible.value) {
      cancelRouteBatch()
      return
    }

    const end = Math.min(currentIndex + BATCH_SIZE, displayedCount)
    for (let i = currentIndex; i < end; i++) {
      if (routes[i]) {
        routes[i].collapsed = false
      }
    }
    currentIndex = end
    currentRouteBatchIndex.value = end

    if (currentIndex < displayedCount) {
      routeBatchRafId = scheduleCooperative(processChunk)
    } else {
      isExpandingRoutes.value = false
      routeBatchRafId = null
    }
  }

  routeBatchRafId = scheduleCooperative(processChunk)
}

function collapseAllRoutes() {
  cancelIdle(idleRouteTimer)
  idleRouteTimer = null
  cancelRouteBatch()

  const routes = form.routes
  const total = routes.length
  if (total === 0) return

  // Fast path if already collapsed
  if (routes.every((r) => r.collapsed)) {
    return
  }

  // Instantly mark non-displayed routes in data as collapsed = true (0ms DOM work)
  const displayedCount = displayedRoutes.value.length
  for (let i = displayedCount; i < total; i++) {
    if (routes[i]) {
      routes[i].collapsed = true
    }
  }

  // Small displayed list: collapse immediately
  if (displayedCount <= 5) {
    for (let i = 0; i < displayedCount; i++) {
      if (routes[i]) routes[i].collapsed = true
    }
    return
  }

  // Progressive batching for displayed routes (10 routes/chunk)
  isCollapsingRoutes.value = true
  currentRouteBatchIndex.value = 0
  routeBatchTargetCount.value = displayedCount
  let currentIndex = 0
  const BATCH_SIZE = 10

  const processChunk = () => {
    if (!editDialogVisible.value) {
      cancelRouteBatch()
      return
    }

    const end = Math.min(currentIndex + BATCH_SIZE, displayedCount)
    for (let i = currentIndex; i < end; i++) {
      if (routes[i]) {
        routes[i].collapsed = true
      }
    }
    currentIndex = end
    currentRouteBatchIndex.value = end

    if (currentIndex < displayedCount) {
      routeBatchRafId = scheduleCooperative(processChunk)
    } else {
      isCollapsingRoutes.value = false
      routeBatchRafId = null
    }
  }

  routeBatchRafId = scheduleCooperative(processChunk)
}

function toggleRouteCollapse(r: QuotationRoute) {
  r.collapsed = !r.collapsed
}

interface CarrierOption {
  value: string
  label: string
  fullName: string
}

const vendorOptions: CarrierOption[] = [
  { value: 'SQ', label: 'SQ', fullName: 'Singapore Airlines' },
  { value: 'GA', label: 'GA', fullName: 'Garuda Indonesia' },
  { value: 'CX', label: 'CX', fullName: 'Cathay Pacific' },
  { value: 'EK', label: 'EK', fullName: 'Emirates' },
  { value: 'TK', label: 'TK', fullName: 'Turkish Airlines' },
  { value: 'Land', label: 'Land', fullName: 'Land Transport / Darat' },
  { value: 'Hand Carried', label: 'Hand Carried', fullName: 'Hand Carried' },
  { value: 'Air Cargo', label: 'Air Cargo', fullName: 'Other Air Cargo' },
]

const filteredCarrierOptions = ref<CarrierOption[]>([...vendorOptions])

const handleCarrierFilter = (query: string) => {
  if (!query) {
    filteredCarrierOptions.value = [...vendorOptions]
    return
  }
  const lowerQuery = query.toLowerCase()
  filteredCarrierOptions.value = vendorOptions.filter((item) =>
    item.value.toLowerCase().includes(lowerQuery) ||
    item.label.toLowerCase().includes(lowerQuery) ||
    item.fullName.toLowerCase().includes(lowerQuery)
  )
}

function moveRoute(idx: number, direction: 'up' | 'down') {
  if (!canAddDeleteRouteAndPricing.value) {
    ElMessage.warning('Mengubah urutan rute hanya diizinkan untuk status Draft')
    return
  }
  if (direction === 'up' && idx > 0) {
    const temp = form.routes[idx]
    form.routes[idx] = form.routes[idx - 1]
    form.routes[idx - 1] = temp
  } else if (direction === 'down' && idx < form.routes.length - 1) {
    const temp = form.routes[idx]
    form.routes[idx] = form.routes[idx + 1]
    form.routes[idx + 1] = temp
  }
  form.routes.forEach((r, i) => {
    r.sort_order = i + 1
  })
}

function duplicateRoute(idx: number) {
  if (!canAddDeleteRouteAndPricing.value) {
    ElMessage.warning('Menduplikasi rute hanya diizinkan untuk status Draft')
    return
  }
  const source = form.routes[idx]
  if (!source) return
  const cloned: QuotationRoute = {
    ...JSON.parse(JSON.stringify(source)),
    route_id: undefined,
    _uid: generateUid(),
    route_name: source.route_name ? `${source.route_name} (Copy)` : 'Copy of Route',
    collapsed: false,
    viseverse: isViseverseDisabled(source) ? false : !!source.viseverse,
    pricing_items: (source.pricing_items || []).map((pi) => ({
      ...JSON.parse(JSON.stringify(pi)),
      item_id: undefined,
      _uid: generateUid(),
    })),
  }
  form.routes.splice(idx + 1, 0, cloned)
  form.routes.forEach((r, i) => {
    r.sort_order = i + 1
  })
  ElMessage.success(`Route duplicated as "${cloned.route_name}"`)
}

function addRoute() {
  if (!canAddDeleteRouteAndPricing.value) {
    ElMessage.warning('Menambah rute baru hanya diizinkan untuk status Draft')
    return
  }
  form.routes.unshift({
    _uid: generateUid(),
    collapsed: false,
    route_name: '',
    carrier_code: '',
    route_type: 'domestic',
    origin: '',
    destination: '',
    origin_name: '',
    destination_name: '',
    origin_post_code: '',
    dest_post_code: '',
    viseverse: false,
    sort_order: 1,
    pricing_items: [],
  })
  form.routes.forEach((r, idx) => {
    r.sort_order = idx + 1
  })
}

function removeRoute(idx: number) {
  if (!canAddDeleteRouteAndPricing.value) {
    ElMessage.warning('Menghapus rute hanya diizinkan untuk status Draft')
    return
  }
  form.routes.splice(idx, 1)
  form.routes.forEach((r, i) => {
    r.sort_order = i + 1
  })
}

function addPricingItem(routeIdx: number) {
  if (!canAddDeleteRouteAndPricing.value) {
    ElMessage.warning('Menambah item pricing hanya diizinkan untuk status Draft')
    return
  }
  if (!form.routes[routeIdx].pricing_items) {
    form.routes[routeIdx].pricing_items = []
  }
  form.routes[routeIdx].pricing_items.push({
    _uid: generateUid(),
    charge_name: '',
    min_value_tier: null,
    max_value_tier: null,
    rate_amount: null,
    is_include_vat: null,
    charge_denom: 'USD',
    charge_matrix: 'per_shipment',
    sort_order: form.routes[routeIdx].pricing_items.length + 1,
  })
  const routeUid = form.routes[routeIdx]._uid
  if (routeUid && visiblePricingCountMap.value[routeUid] !== undefined) {
    visiblePricingCountMap.value[routeUid] = form.routes[routeIdx].pricing_items.length
  }
}

function removePricingItem(routeIdx: number, pIdx: number) {
  if (!canAddDeleteRouteAndPricing.value) {
    ElMessage.warning('Menghapus item pricing hanya diizinkan untuk status Draft')
    return
  }
  form.routes[routeIdx].pricing_items?.splice(pIdx, 1)
}

function isViseverseDisabled(r: { route_type?: string }): boolean {
  return r.route_type === 'export' || r.route_type === 'import'
}

function handleRouteTypeChange(r: { route_type?: string; viseverse?: boolean }) {
  if (isViseverseDisabled(r)) {
    r.viseverse = false
  }
}

function handleOriginInput(r: any, val: string) {
  r.origin = val
  const trimmed = (val || '').trim()
  if (/^\d{5}$/.test(trimmed)) {
    r.origin_post_code = trimmed
    r.origin_name = ''
  } else {
    r.origin_name = trimmed
    r.origin_post_code = ''
  }
}

function handleDestInput(r: any, val: string) {
  r.destination = val
  const trimmed = (val || '').trim()
  if (/^\d{5}$/.test(trimmed)) {
    r.dest_post_code = trimmed
    r.destination_name = ''
  } else {
    r.destination_name = trimmed
    r.dest_post_code = ''
  }
}

function isTieringMatrix(matrix?: string): boolean {
  return matrix === 'per_kg' || matrix === 'per_value' || matrix === 'progressive_val_per_base'
}

function isPercentOnlyMatrix(matrix?: string): boolean {
  return matrix === 'per_base' || matrix === 'per_vaulting' || matrix === 'progressive_val_per_base' || matrix === 'per_holiday_base'
}

function hasTierValue(val: any): boolean {
  if (val === null || val === undefined || val === '') return false
  const n = Number(val)
  return !isNaN(n)
}

function hasMaxTierValue(val: any): boolean {
  if (val === null || val === undefined || val === '') return false
  const n = Number(val)
  return !isNaN(n) && n > 0
}

function getRatePrecision(denom?: string): number {
  if (denom === 'Percent') return 6
  if (denom === 'IDR') return 0
  return 2 // default USD
}

function getRateStep(denom?: string): number {
  if (denom === 'Percent') return 0.000001
  if (denom === 'IDR') return 1000
  return 0.01 // default USD
}

const focusedRateItem = ref<any>(null)

function onRateInputFocus(pi: any) {
  focusedRateItem.value = pi
}

function onRateInputBlur(event: FocusEvent, pi: any) {
  if (focusedRateItem.value === pi) {
    focusedRateItem.value = null
  }
  const target = event.target as HTMLInputElement | null
  if (target && target.value) {
    let clean = target.value
    if (clean.includes(',')) {
      clean = clean.replace(/,0+$/, '').replace(/(,\d*?[1-9])0+$/, '$1').replace(/,$/, '')
      target.value = clean
    }
  }
}

function formatRateInputWithItem(value: number | string | null | undefined, pi: any): string {
  if (value === null || value === undefined || value === '') return ''
  const str = String(value)
  const parts = str.split('.')
  const intPart = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, '.')
  if (parts.length > 1) {
    let decPart = parts.slice(1).join('')
    if (focusedRateItem.value !== pi) {
      // Saat blur (tidak fokus): hilangkan 0 di belakang koma dan koma gantung
      decPart = decPart.replace(/0+$/, '')
      return decPart ? (intPart + ',' + decPart) : intPart
    }
    // Saat fokus/sedang mengetik: pertahankan koma dan angka yang sedang diketik
    return intPart + ',' + decPart
  }
  return intPart
}

function parseRateInput(value: string): string {
  if (!value) return ''
  return value.replace(/\./g, '').replace(/,/g, '.')
}

function onChargeMatrixChange(pi: any) {
  if (isPercentOnlyMatrix(pi.charge_matrix)) {
    pi.charge_denom = 'Percent'
  }
  if (pi.charge_matrix === 'per_excess_weight') {
    if (pi.charge_denom === 'Percent') {
      pi.charge_denom = 'USD'
    }
    pi.min_value_tier = null
    pi.max_value_tier = null
  }
  if (pi.charge_matrix === 'per_additional_kg') {
    pi.max_value_tier = null
  } else if (!isTieringMatrix(pi.charge_matrix)) {
    pi.min_value_tier = null
    pi.max_value_tier = null
  }
}

async function submitForm() {
  if (isEditing.value && !isQuotationAdmin.value && (originalStatus.value === 'Expired' || originalStatus.value === 'Archived' || originalStatus.value === 'Archieved')) {
    ElMessage.warning('Quotation dengan status Expired atau Archived terkunci dan tidak dapat diubah melalui form.')
    return
  }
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

    if (form.routes && form.routes.length > 0) {
      const seenRoutes = new Set<string>()
      for (let rIdx = 0; rIdx < form.routes.length; rIdx++) {
        const r = form.routes[rIdx]
        if (!r.route_name || !r.route_name.trim()) {
          visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
          r.collapsed = false
          ElMessage.warning(`Nama rute #${rIdx + 1} wajib diisi`)
          nextTick(() => {
            const cards = document.querySelectorAll('.route-builder-card')
            const card = cards[rIdx] as HTMLElement | null
            card?.scrollIntoView({ behavior: 'smooth', block: 'center' })
            const input = card?.querySelector('.route-inputs-line input') as HTMLElement | null
            input?.focus()
          })
          return
        }

        const hasOrigin = Boolean((r.origin || r.origin_name || r.origin_post_code || '').trim())
        if (!hasOrigin) {
          visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
          r.collapsed = false
          ElMessage.warning(`Rute '${r.route_name}' wajib memiliki Origin (Nama atau Kode Pos 5 Digit)`)
          return
        }
        const hasDest = Boolean((r.destination || r.destination_name || r.dest_post_code || '').trim())
        if (!hasDest) {
          visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
          r.collapsed = false
          ElMessage.warning(`Rute '${r.route_name}' wajib memiliki Destination (Nama atau Kode Pos 5 Digit)`)
          return
        }
        const key = `${r.route_name.trim().toLowerCase()}|${(r.carrier_code || '').trim().toLowerCase()}`
        if (seenRoutes.has(key)) {
          visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
          r.collapsed = false
          ElMessage.error(`Rute '${r.route_name}' dengan carrier '${r.carrier_code || '-'}' duplikat. Rute + carrier harus unik.`)
          nextTick(() => {
            const cards = document.querySelectorAll('.route-builder-card')
            const card = cards[rIdx] as HTMLElement | null
            card?.scrollIntoView({ behavior: 'smooth', block: 'center' })
          })
          return
        }
        seenRoutes.add(key)

        if (r.pricing_items) {
          for (let pIdx = 0; pIdx < r.pricing_items.length; pIdx++) {
            const pi = r.pricing_items[pIdx]
            if (!pi.charge_name || !pi.charge_name.trim()) {
              visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
              r.collapsed = false
              ElMessage.warning(`Item #${pIdx + 1} pada rute '${r.route_name}' wajib memiliki Charge Name`)
              nextTick(() => {
                const cards = document.querySelectorAll('.route-builder-card')
                const card = cards[rIdx] as HTMLElement | null
                card?.scrollIntoView({ behavior: 'smooth', block: 'center' })
              })
              return
            }
            if (pi.charge_denom === 'Percent') {
              if (pi.rate_amount === null || pi.rate_amount === undefined || pi.rate_amount <= 0 || pi.rate_amount > 100) {
                visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
                r.collapsed = false
                ElMessage.error(`Item '${pi.charge_name}': Rate Amount harus > 0 dan <= 100 ketika Denomination adalah Percent`)
                nextTick(() => {
                  const cards = document.querySelectorAll('.route-builder-card')
                  const card = cards[rIdx] as HTMLElement | null
                  card?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                })
                return
              }
            }
            if (isPercentOnlyMatrix(pi.charge_matrix)) {
              if (pi.charge_denom !== 'Percent') {
                visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
                r.collapsed = false
                ElMessage.error(`Item '${pi.charge_name}': Matrix '${pi.charge_matrix}' hanya boleh menggunakan Denomination 'Percent' (%)`)
                return
              }
            }
            if (isTieringMatrix(pi.charge_matrix) && pi.charge_matrix !== 'progressive_val_per_base') {
              const minT = (pi.min_value_tier === '' || pi.min_value_tier === null || pi.min_value_tier === undefined) ? null : Number(pi.min_value_tier)
              const maxT = (pi.max_value_tier === '' || pi.max_value_tier === null || pi.max_value_tier === undefined) ? null : Number(pi.max_value_tier)
              if (minT !== null && maxT !== null && maxT > 0 && minT > maxT) {
                visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
                r.collapsed = false
                ElMessage.error(`Item '${pi.charge_name}': Min Value Tier tidak boleh lebih besar dari Max Value Tier`)
                return
              }
            }
          }

          const hasBaseMatrix = r.pricing_items.some(pi => pi.charge_matrix === 'per_base' || pi.charge_matrix === 'per_holiday_base' || pi.charge_matrix === 'progressive_val_per_base')
          if (hasBaseMatrix) {
            const hasBaseCharge = r.pricing_items.some(pi => {
              const cn = (pi.charge_name || '').trim().toLowerCase()
              return cn.includes('base charge') || cn.includes('base price') || cn === 'charge' || cn.includes('base')
            })
            if (!hasBaseCharge) {
              visibleRouteCount.value = Math.max(visibleRouteCount.value, rIdx + 1)
              r.collapsed = false
              ElMessage.error(`Rute '${r.route_name}' memiliki matrix 'per_base'/'progressive_val_per_base', wajib memiliki Pricing Item dengan Charge Name 'Base Charge'`)
              return
            }
          }
        }
      }
    }

    submitLoading.value = true
    try {
      const sanitizedRoutes = form.routes.map((r, rIdx) => {
        const origRaw = ((r.origin !== undefined && r.origin !== null ? r.origin : (r.origin_post_code || r.origin_name)) || '').trim()
        let origName = ''
        let origPost = ''
        if (/^\d{5}$/.test(origRaw)) {
          origPost = origRaw
        } else {
          origName = origRaw
        }

        const destRaw = ((r.destination !== undefined && r.destination !== null ? r.destination : (r.dest_post_code || r.destination_name)) || '').trim()
        let destName = ''
        let destPost = ''
        if (/^\d{5}$/.test(destRaw)) {
          destPost = destRaw
        } else {
          destName = destRaw
        }

        return {
          route_id: r.route_id,
          route_name: r.route_name,
          carrier_code: r.carrier_code,
          route_type: r.route_type,
          origin_name: origName,
          destination_name: destName,
          origin_post_code: origPost || undefined,
          dest_post_code: destPost || undefined,
          viseverse: isViseverseDisabled(r) ? false : !!r.viseverse,
          sort_order: rIdx + 1,
          pricing_items: (r.pricing_items || []).map((pi, pIdx) => {
            let minVal: number | null = (pi.min_value_tier === '' || pi.min_value_tier === undefined || pi.min_value_tier === null) ? null : Number(pi.min_value_tier)
            let maxVal: number | null = (pi.max_value_tier === '' || pi.max_value_tier === undefined || pi.max_value_tier === null) ? null : Number(pi.max_value_tier)
            if (maxVal !== null && maxVal <= 0) {
              maxVal = null
            }
            if (pi.charge_matrix === 'per_additional_kg') {
              maxVal = null
            } else if (!isTieringMatrix(pi.charge_matrix)) {
              minVal = null
              maxVal = null
            }
            return {
              item_id: pi.item_id,
              charge_name: pi.charge_name,
              min_value_tier: minVal,
              max_value_tier: maxVal,
              rate_amount: pi.rate_amount,
              is_include_vat: pi.is_include_vat || null,
              charge_denom: isPercentOnlyMatrix(pi.charge_matrix) ? 'Percent' : pi.charge_denom,
              charge_matrix: pi.charge_matrix,
              sort_order: pIdx + 1,
            }
          }),
        }
      })

      const formattedCommodity = splitCommodities(formCommodities.value)
      form.commodity = formattedCommodity

      const payload: Record<string, any> = {
        client_id: form.client_id,
        client_name: form.client_name,
        shipping_method: form.shipping_method,
        commodity: formattedCommodity,
        quotation_validity: form.quotation_validity,
        validity_date: form.validity_date,
        remark: form.remark,
        status: form.status,
        routes: sanitizedRoutes,
      }
      if (form.quotation_no && form.quotation_no.trim() !== '') {
        payload.quotation_no = form.quotation_no.trim()
      }

      if (isEditing.value && editingId.value) {
        await quotationService.update(editingId.value, payload)
        ElMessage.success('Quotation updated successfully')
      } else {
        await quotationService.create(payload)
        ElMessage.success('Quotation created successfully')
      }
      editDialogVisible.value = false
      loadQuotations()
    } catch (err: unknown) {
      const resp = (err as { response?: { data?: { errors?: Record<string, string[]> | string; message?: string } } })?.response?.data
      if (resp?.errors && typeof resp.errors === 'object') {
        const firstField = Object.keys(resp.errors)[0]
        const detail = resp.errors[firstField]?.[0] || 'Validation failed'
        ElMessage.error(`${firstField}: ${detail}`)
        nextTick(() => {
          const el = document.querySelector(`[prop="${firstField}"] input, [prop="${firstField}"] select, [name="${firstField}"]`) as HTMLElement | null
          if (el) {
            el.focus()
            el.scrollIntoView({ behavior: 'smooth', block: 'center' })
          }
        })
      } else {
        ElMessage.error(resp?.message || 'Operation failed')
      }
    } finally {
      submitLoading.value = false
    }
  })
}

function confirmDelete(row: Quotation) {
  if (!isQuotationAdmin.value && !canDeleteStatus(row.status)) {
    ElMessage.warning(`Hanya quotation berstatus Draft yang dapat dihapus. Status '${row.status}' tidak dapat dihapus.`)
    return
  }
  ElMessageBox.confirm(
    `Are you sure you want to delete quotation "${row.quotation_no}" for ${row.client_name}?`,
    'Confirm Deletion',
    {
      confirmButtonText: 'Delete',
      cancelButtonText: 'Cancel',
      type: 'warning',
    }
  )
    .then(async () => {
      try {
        await quotationService.delete(row.quotation_id)
        ElMessage.success('Quotation deleted successfully')
        loadQuotations()
      } catch (err: unknown) {
        const msg = (err as { response?: { data?: { message?: string } } })?.response?.data?.message || 'Delete failed'
        ElMessage.error(msg)
      }
    })
    .catch(() => { })
}

function handlePrint() {
  window.print()
}

function formatDate(val: string): string {
  if (!val) return '-'
  return val.substring(0, 10)
}

function formatNumber(num: number): string {
  if (num === null || num === undefined) return '-'
  return new Intl.NumberFormat('id-ID', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(num)
}

function formatMatrix(matrix: string): string {
  if (!matrix) return ''
  return matrix.replace(/_/g, ' ')
}

function formatRouteTitle(name: string, index: number): string {
  const trimmed = (name || '').trim()
  const clean = trimmed.replace(/^\d+[\.\)]\s*/, '')
  return `${index + 1}. ${clean || trimmed || 'Unnamed Route'}`
}

const archivingId = ref<number | null>(null)

async function confirmArchive(row: Quotation) {
  const id = row.quotation_id || (row as any).id
  try {
    await ElMessageBox.confirm(
      `Apakah Anda yakin ingin mengarsipkan quotation "${row.quotation_no}"? Quotation yang diarsipkan akan terkunci permanen.`,
      'Konfirmasi Arsip Quotation',
      {
        confirmButtonText: 'Arsipkan',
        cancelButtonText: 'Batal',
        type: 'warning',
      }
    )
    archivingId.value = id
    await quotationService.update(id, { status: 'Archived' })
    ElMessage.success(`Quotation "${row.quotation_no}" berhasil diarsipkan`)
    loadQuotations()
  } catch (e: any) {
    if (e !== 'cancel') {
      ElMessage.error(e?.response?.data?.message || 'Gagal mengarsipkan quotation')
    }
  } finally {
    archivingId.value = null
  }
}

async function archiveCurrentQuotation() {
  if (!editingId.value) return
  try {
    await ElMessageBox.confirm(
      `Apakah Anda yakin ingin mengarsipkan quotation ini? Status akan berubah menjadi Archived dan terkunci permanen.`,
      'Konfirmasi Arsip Quotation',
      {
        confirmButtonText: 'Arsipkan',
        cancelButtonText: 'Batal',
        type: 'warning',
      }
    )
    archivingId.value = editingId.value
    await quotationService.update(editingId.value, { status: 'Archived' })
    ElMessage.success('Quotation berhasil diarsipkan')
    editDialogVisible.value = false
    loadQuotations()
  } catch (e: any) {
    if (e !== 'cancel') {
      ElMessage.error(e?.response?.data?.message || 'Gagal mengarsipkan quotation')
    }
  } finally {
    archivingId.value = null
  }
}

const STATUS_OPTIONS = ['Draft', 'Issued', 'Accepted', 'Rejected', 'Expired', 'Archived']

function removeStatusFilterTag(statusToRemove: string) {
  if (!Array.isArray(filter.status)) return
  filter.status = filter.status.filter((s) => s !== statusToRemove)
  handleSearch()
}

function getStatusTagType(status: string): 'success' | 'primary' | 'danger' | 'warning' | 'info' {
  switch (status?.toLowerCase()) {
    case 'accepted':
      return 'success'
    case 'issued':
      return 'primary'
    case 'rejected':
      return 'danger'
    case 'expired':
      return 'warning'
    case 'archived':
    case 'archieved':
      return 'info'
    default:
      return 'info'
  }
}
</script>

<style scoped>
.quotation-management {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.glass-panel {
  background: var(--card-bg, rgba(255, 255, 255, 0.85));
  backdrop-filter: blur(12px);
  border: 1px solid var(--border-color, rgba(220, 225, 235, 0.6));
  border-radius: 12px;
  padding: 20px;
  box-shadow: 0 4px 20px rgba(0, 0, 0, 0.04);
}

.filter-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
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
  color: var(--text-secondary, #606266);
  text-transform: uppercase;
  letter-spacing: 0.5px;
}

.filter-actions {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.action-toolbar {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--border-color, #ebeef5);
}

.code-badge {
  display: inline-flex;
  align-items: center;
  background: var(--code-bg, rgba(64, 158, 255, 0.08));
  padding: 4px 8px;
  border-radius: 6px;
  color: var(--el-color-primary, #409eff);
}

.client-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.client-id-tag {
  width: fit-content;
}

.action-btn-group {
  display: flex;
  gap: 6px;
  justify-content: flex-end;
}

.pagination-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--border-color, #ebeef5);
}

/* Quotation Document View Modal & Scaling Styling */
:deep(.quotation-preview-dialog) {
  width: min(900px, 94vw) !important;
  max-width: 900px !important;
  border-radius: 12px;
}

:deep(.quotation-preview-dialog .el-dialog__header) {
  padding: 14px 18px 10px;
  margin-right: 0;
  border-bottom: 1px solid var(--border-color, #e4e7ed);
}

:deep(.quotation-preview-dialog .el-dialog__body) {
  padding: 16px 20px !important;
  max-height: calc(85vh - 110px);
  overflow-y: auto;
}

.document-viewport {
  width: 100%;
  position: relative;
}

.document-viewport.is-responsive-view {
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
}

.document-scale-sizer {
  width: 100%;
  transition: width 0.15s ease-out, height 0.15s ease-out;
}

.document-scale-wrapper {
  width: 100%;
  transition: transform 0.15s ease-out;
}

/* Scaling actively applied by Vue */
.document-viewport.is-scaled .document-scale-sizer {
  position: relative;
  margin: 0 auto;
}

.document-viewport.is-scaled .document-scale-wrapper {
  position: absolute;
  top: 0;
  left: 0;
  width: 800px;
  transform-origin: top left;
}

.document-viewport.is-scaled .document-container {
  width: 800px;
  box-sizing: border-box;
  padding: 24px;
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

/* Document Preview Styling */
.document-container {
  background: #ffffff;
  color: #1f2937;
  padding: 32px;
  border-radius: 8px;
  border: 1px solid #e5e7eb;
  font-family: inherit;
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.05);
}

.doc-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 20px;
  border-bottom: 2px solid #1e3a8a;
  margin-bottom: 20px;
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
  margin-top: -2px;
}

.doc-title-block {
  text-align: right;
}

.doc-title {
  font-size: 22px;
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
  border: 1px solid #d1d5db;
  border-radius: 6px;
  overflow: hidden;
  margin-bottom: 24px;
}

.meta-row {
  display: flex;
  border-bottom: 1px solid #e5e7eb;
}

.meta-row:last-child {
  border-bottom: none;
}

.meta-label {
  width: 200px;
  background: #f9fafb;
  padding: 10px 14px;
  font-weight: 600;
  font-size: 13px;
  color: #374151;
  border-right: 1px solid #e5e7eb;
}

.meta-value {
  padding: 10px 14px;
  font-size: 13px;
  color: #111827;
  flex: 1;
}

.section-title {
  font-size: 16px;
  font-weight: 700;
  margin: 20px 0 12px 0;
  color: #1f2937;
}

.route-pricing-block {
  margin-bottom: 24px;
  border: 1px solid #e5e7eb;
  border-radius: 6px;
  overflow: hidden;
}

.route-pricing-header {
  background: #f3f4f6;
  padding: 10px 16px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  border-bottom: 1px solid #e5e7eb;
}

.route-title-text {
  font-weight: 700;
  font-size: 14px;
  color: #1e3a8a;
}

.route-carrier-pill {
  font-size: 11px;
  background: #dbeafe;
  color: #1e40af;
  padding: 2px 8px;
  border-radius: 4px;
}

.doc-price-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12px;
}

.doc-price-table th {
  background: #fafafa;
  padding: 8px 12px;
  text-align: left;
  border-bottom: 1px solid #e5e7eb;
  color: #4b5563;
  font-weight: 600;
}

.doc-price-table td {
  padding: 10px 12px;
  border-bottom: 1px solid #f3f4f6;
}

.doc-price-table tr:last-child td {
  border-bottom: none;
}

.optional-pill {
  margin-left: 6px;
}

/* Document preview paper styling: ensure tags remain on a crisp light palette even in dark mode */
:deep(.document-container .el-tag) {
  font-weight: 600;
}

:deep(.document-container .el-tag--info) {
  background-color: #f3f4f6 !important;
  border-color: #e5e7eb !important;
  color: #4b5563 !important;
}

:deep(.document-container .el-tag--warning) {
  background-color: #fef3c7 !important;
  border-color: #fde68a !important;
  color: #92400e !important;
}

:deep(.document-container .el-tag--success) {
  background-color: #dcfce7 !important;
  border-color: #bbf7d0 !important;
  color: #166534 !important;
}

:deep(.document-container .el-tag--primary) {
  background-color: #dbeafe !important;
  border-color: #bfdbfe !important;
  color: #1e40af !important;
}


/* Quotation Form Modal Dialog Responsive Sizing */
:deep(.quotation-form-dialog) {
  width: min(980px, 95vw) !important;
  max-width: 980px !important;
  margin: 2vh auto !important;
  border-radius: 12px;
}

:deep(.quotation-form-dialog .el-dialog__header) {
  padding: 14px 18px 10px;
  margin-right: 0;
  border-bottom: 1px solid var(--border-color, #e4e7ed);
}

:deep(.quotation-form-dialog .el-dialog__body) {
  padding: 12px 16px !important;
  max-height: calc(85vh - 105px);
  overflow-y: auto;
}

:deep(.quotation-form-dialog .el-dialog__footer) {
  padding: 10px 16px 12px;
  border-top: 1px solid var(--border-color, #e4e7ed);
}

/* Builder Cards & Form Spacing */
.quotation-form .el-form-item {
  margin-bottom: 10px;
}

.quotation-form .el-form-item__label {
  padding-bottom: 2px !important;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary, #606266);
}

.form-section-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--el-color-primary, #409eff);
  margin-top: 12px;
  margin-bottom: 10px;
  display: flex;
  align-items: center;
  gap: 8px;
}

.routes-section-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 16px;
  padding-top: 12px;
  border-top: 1px solid var(--border-color, #ebeef5);
}

.form-grid-3 {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 10px 12px;
}

.form-grid-4 {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 10px 12px;
}

.form-grid-2 {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 10px 12px;
}

.routes-action-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 12px;
  background: var(--el-fill-color-light, #f5f7fa);
  border-radius: 8px;
  border: 1px solid var(--border-color, #e4e7ed);
  margin-bottom: 12px;
}

.routes-stats {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary, #303133);
}

.routes-bulk-actions {
  display: flex;
  gap: 8px;
}

.route-builder-card {
  padding: 10px 12px;
  margin-bottom: 10px;
  border: 1px solid var(--border-color, #e4e7ed);
  border-radius: 8px;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
  background: var(--card-bg, #ffffff);
  content-visibility: auto;
  contain-intrinsic-size: auto 380px;
}

.route-builder-card.route-collapsed,
.route-builder-card.is-collapsed {
  background: var(--el-fill-color-lighter, #fafafa);
  padding: 8px 12px;
  contain-intrinsic-size: auto 55px;
}

.load-more-routes-wrap {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 10px;
  margin-top: 8px;
  background: var(--el-fill-color-lighter, #f8fafc);
  border: 1px dashed var(--border-color, #e2e8f0);
  border-radius: 8px;
}

.routes-progress-info {
  font-size: 13px;
  color: var(--text-secondary, #64748b);
  font-weight: 500;
}

.route-builder-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 0;
}

.route-builder-card:not(.route-collapsed):not(.is-collapsed) .route-builder-header {
  margin-bottom: 10px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--el-border-color-lighter, #ebeef5);
}

.route-header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
}

.btn-collapse {
  padding: 4px 6px;
  font-size: 14px;
}

.route-badge {
  font-size: 11px;
  font-weight: 700;
  background: var(--el-color-primary, #409eff);
  color: #fff;
  padding: 2px 7px;
  border-radius: 4px;
  letter-spacing: 0.5px;
  flex-shrink: 0;
}

.route-pill-summary {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  cursor: pointer;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.route-summary-title {
  font-weight: 600;
  color: var(--text-primary, #303133);
}

.route-actions-top {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.route-inputs-line {
  display: grid;
  grid-template-columns: minmax(160px, 1.8fr) 115px 95px 1fr 1fr auto;
  gap: 8px;
  align-items: center;
  margin-bottom: 10px;
}

.route-input-viseverse {
  margin: 0;
  white-space: nowrap;
}

.route-input-name {
  width: 100%;
}

.route-input-type,
.route-input-carrier,
.route-input-origin,
.route-input-dest,
.route-input-postcode {
  width: 100%;
}

/* Pricing Items Breakdown Refined Responsive Layout */
.pricing-items-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
  padding-bottom: 6px;
  border-bottom: 1px dashed var(--border-color, #e4e7ed);
}

.pricing-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
}

.pricing-title-text {
  font-size: 12px;
  font-weight: 700;
  text-transform: uppercase;
  letter-spacing: 0.5px;
  color: var(--text-primary, #303133);
}

.pricing-count-tag {
  font-size: 11px;
  font-weight: 600;
}

.no-pricing-items-alert {
  padding: 10px 12px;
  background: var(--el-fill-color-light, #f5f7fa);
  border-radius: 6px;
  font-size: 12px;
  color: var(--text-secondary, #909399);
  text-align: center;
  margin-bottom: 8px;
  border: 1px dashed var(--border-color, #e4e7ed);
}

.pricing-item-card {
  padding: 8px 10px;
  margin-bottom: 8px;
  background: var(--el-bg-color, #ffffff);
  border: 1px solid var(--border-color, #e4e7ed);
  border-radius: 6px;
  transition: border-color 0.2s ease, box-shadow 0.2s ease;
  content-visibility: auto;
  contain-intrinsic-size: auto 75px;
}

.pricing-item-card:hover {
  border-color: var(--el-color-primary-light-5, #a0cfff);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.04);
}

.pricing-item-card:last-child {
  margin-bottom: 4px;
}

.pi-header-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.pi-badge {
  font-size: 11px;
  font-weight: 700;
  color: var(--el-color-primary, #409eff);
  background: var(--el-color-primary-light-9, rgba(64, 158, 255, 0.1));
  border: 1px solid var(--el-color-primary-light-7, rgba(64, 158, 255, 0.25));
  border-radius: 4px;
  padding: 2px 6px;
  min-width: 26px;
  text-align: center;
  flex-shrink: 0;
  line-height: 1.2;
}

.pi-name-field {
  flex: 1;
  min-width: 0;
}

.pi-name-field :deep(.el-input__wrapper) {
  font-weight: 500;
}

.pi-action-buttons {
  display: flex;
  align-items: center;
  gap: 2px;
  flex-shrink: 0;
}

.pi-btn-copy,
.pi-btn-del {
  padding: 4px 6px;
}

.pi-details-grid {
  display: grid;
  grid-template-columns: minmax(90px, 0.5fr) minmax(95px, 0.8fr) minmax(85px, 0.7fr) minmax(160px, 1.5fr) minmax(90px, 0.6fr);
  gap: 8px 12px;
  align-items: end;
  background: var(--el-fill-color-lighter, #fafafa);
  padding: 6px 8px;
  border-radius: 4px;
  border: 1px solid var(--el-border-color-lighter, #f2f3f5);
}

.pi-col {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.pi-col-label {
  font-size: 11px;
  font-weight: 600;
  color: var(--text-secondary, #909399);
  line-height: 1;
  white-space: nowrap;
}

.pi-tier-inputs {
  display: flex;
  align-items: center;
  gap: 4px;
}

.pi-input-num {
  width: 100% !important;
  min-width: 70px;
}

.pi-range-sep {
  color: var(--text-secondary, #909399);
  font-weight: 600;
  font-size: 12px;
  flex-shrink: 0;
}

.pi-rate-inputs {
  display: flex;
  align-items: center;
  gap: 4px;
}

.pi-rate-amount-input {
  flex: 1;
  min-width: 80px;
  width: 100% !important;
}

.pi-currency-input,
.pi-currency-select {
  width: 78px !important;
  flex-shrink: 0;
}

.pi-perc-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  font-weight: 700;
  color: var(--el-color-warning, #e6a23c);
  background: var(--el-color-warning-light-9, rgba(230, 162, 60, 0.1));
  border: 1px solid var(--el-color-warning-light-7, rgba(230, 162, 60, 0.25));
  border-radius: 4px;
  padding: 0 8px;
  height: 24px;
  flex-shrink: 0;
}

.pi-unit-select,
.pi-formula-select {
  width: 100% !important;
}

.pi-vat-col {
  min-width: 105px;
}

.pi-vat-select {
  width: 100% !important;
  min-width: 105px;
}

/* Tablet & Mobile Responsiveness */
@media (max-width: 960px) {
  .pi-details-grid {
    grid-template-columns: 1fr 1fr;
    gap: 8px 10px;
  }

  .route-inputs-line {
    grid-template-columns: 1fr 1fr;
  }

  .route-input-name {
    grid-column: 1 / -1;
  }
}

@media (max-width: 768px) {

  .form-grid-3,
  .form-grid-4 {
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }

  .form-grid-2 {
    grid-template-columns: 1fr;
    gap: 8px;
  }

  .action-toolbar {
    justify-content: flex-start;
    width: 100%;
  }

  /* Document Modal Sizing on Mobile */
  :deep(.quotation-preview-dialog) {
    width: 96vw !important;
  }

  :deep(.quotation-preview-dialog .el-dialog__body) {
    padding: 8px 6px !important;
    max-height: calc(88vh - 100px);
  }
}

@media (max-width: 640px) {

  .form-grid-3,
  .form-grid-4,
  .form-grid-2 {
    grid-template-columns: 1fr;
    gap: 8px;
  }

  .routes-section-header {
    flex-direction: column;
    align-items: flex-start;
    gap: 8px;
  }

  .routes-header-actions {
    width: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .route-filter-input {
    width: 100% !important;
    margin-right: 0 !important;
  }

  .route-inputs-line {
    grid-template-columns: 1fr;
    gap: 6px;
  }

  .pi-header-row {
    flex-wrap: wrap;
    gap: 6px;
  }

  .pi-badge {
    order: 1;
  }

  .pi-action-buttons {
    order: 2;
    margin-left: auto;
  }

  .pi-name-field {
    order: 3;
    width: 100%;
    flex: 1 1 100%;
  }

  .pi-details-grid {
    grid-template-columns: 1fr;
    gap: 6px;
    padding: 6px;
  }

  .pi-flags-group {
    flex-wrap: wrap;
    height: auto;
    gap: 6px;
  }
}

/* SSE Import Progress Styling */
.import-progress-container {
  padding: 10px 0;
}

.progress-status-header {
  display: flex;
  align-items: center;
  gap: 16px;
  background: var(--el-color-primary-light-9, rgba(64, 158, 255, 0.08));
  border: 1px solid var(--el-color-primary-light-7, rgba(64, 158, 255, 0.2));
  padding: 16px;
  border-radius: 10px;
}

.progress-text-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.progress-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
  color: var(--text-primary, #303133);
}

.progress-step-desc {
  margin: 0;
  font-size: 13px;
  color: var(--text-secondary, #606266);
}

.job-detail-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 8px;
  padding: 4px 0;
}

/* Background Jobs Drawer Styling */
.jobs-drawer-content {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.jobs-drawer-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-color, #ebeef5);
}

.jobs-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.job-card {
  padding: 14px;
  border-radius: 8px;
  background: var(--card-bg, rgba(255, 255, 255, 0.9));
  border: 1px solid var(--border-color, #ebeef5);
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.03);
  display: flex;
  flex-direction: column;
  gap: 8px;
  transition: all 0.2s ease;
}

.job-card:hover {
  box-shadow: 0 4px 12px rgba(0, 0, 0, 0.08);
  border-color: var(--el-color-primary-light-5, #a0cfff);
}

.job-card-top {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.job-top-right {
  display: flex;
  align-items: center;
  gap: 6px;
}

.btn-dismiss-job {
  color: var(--el-color-info, #909399);
  padding: 4px;
}

.btn-dismiss-job:hover {
  color: var(--el-color-danger, #f56c6c);
}

.job-filename {
  font-weight: 600;
  font-size: 14px;
  color: var(--text-primary, #303133);
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.job-card-step {
  font-size: 12px;
  color: var(--text-secondary, #606266);
}

.job-card-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 4px;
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

/* Print Styles for Quotation Document */
@media print {
  .doc-zoom-toolbar {
    display: none !important;
  }

  .document-viewport,
  .document-scale-sizer,
  .document-scale-wrapper {
    position: static !important;
    width: 100% !important;
    height: auto !important;
    transform: none !important;
    overflow: visible !important;
  }

  .document-container {
    width: 100% !important;
    box-shadow: none !important;
    border: none !important;
    padding: 0 !important;
  }

  .route-pricing-block {
    break-inside: avoid !important;
    page-break-inside: avoid !important;
  }

  .doc-logo,
  .doc-logo svg {
    -webkit-print-color-adjust: exact !important;
    print-color-adjust: exact !important;
  }

  .route-pricing-header {
    background: #f3f4f6 !important;
    -webkit-print-color-adjust: exact !important;
    print-color-adjust: exact !important;
  }
}

.quotation-status-alert {
  margin-bottom: 18px;
  border-radius: 8px;
}

.route-lock-badge,
.pricing-lock-badge {
  display: inline-flex;
  align-items: center;
  font-weight: 600;
  border-radius: 4px;
}

.footer-lock-tag {
  display: inline-flex;
  align-items: center;
  font-weight: 600;
  letter-spacing: 0.3px;
}

.commodity-tags-cell {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  align-items: center;
}

.commodity-tag-pill {
  white-space: nowrap;
}
</style>
