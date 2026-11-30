<template>
  <div class="role-management">
    <!-- Filter & Action Header -->
    <div class="glass-panel filter-panel">
      <div class="filter-left">
        <el-input v-model="searchQuery" placeholder="Search role name or description..." clearable class="search-input"
          tabindex="1" @clear="handleFilter" @input="handleFilter">
          <template #prefix>
            <el-icon>
              <Search />
            </el-icon>
          </template>
        </el-input>

        <el-button plain :loading="loading" tabindex="2" @click="fetchRolesAndPermissions">
          <el-icon>
            <Refresh />
          </el-icon> Refresh
        </el-button>
      </div>

      <div class="filter-right">
        <el-button type="primary" class="add-btn" :disabled="!isOnline" tabindex="3" @click="openCreateDialog">
          <el-icon>
            <Plus />
          </el-icon>&nbsp;New Role
        </el-button>
      </div>
    </div>

    <!-- Roles Table Panel -->
    <div class="glass-panel table-panel">
      <el-table v-loading="loading" :data="pagedRoles" style="width: 100%"
        empty-text="No roles found matching the search criteria" class="custom-table">
        <el-table-column v-if="!isMobile" type="index"
          :index="(i: number) => (pagination.page - 1) * pagination.limit + i + 1" label="No." width="65"
          align="center" />

        <el-table-column prop="name" label="Role Name" min-width="180">
          <template #default="{ row }">
            <div class="role-name-cell">
              <el-tag :type="row.name.toLowerCase() === 'admin' ? 'danger' : 'primary'" effect="dark" round
                class="role-badge">
                {{ row.name }}
              </el-tag>
              <span class="role-id">#{{ row.id }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="description" label="Description" min-width="260" show-overflow-tooltip>
          <template #default="{ row }">
            <span class="desc-text">{{ row.description || 'No description provided' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="Permissions" min-width="200">
          <template #default="{ row }">
            <div class="permissions-cell">
              <el-tag v-if="getRolePermCount(row) > 0" type="info" effect="plain" round size="small"
                class="perm-count-badge">
                {{ getRolePermCount(row) }} permissions
              </el-tag>
              <span v-else class="text-muted">None assigned</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="Actions" width="180" align="center" :fixed="isDesktop ? 'right' : false">
          <template #default="{ row }">
            <div class="action-buttons">
              <!-- Quick Manage Permissions -->
              <el-tooltip content="Manage Permissions" placement="top">
                <el-button type="warning" plain size="small" circle @click="openPermissionsDialog(row)">
                  <el-icon>
                    <Key />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <!-- Edit Role -->
              <el-tooltip content="Edit Role" placement="top">
                <el-button type="primary" plain size="small" circle @click="openEditDialog(row)">
                  <el-icon>
                    <Edit />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <!-- Delete Role -->
              <el-tooltip v-if="row.name.toLowerCase() === 'admin'" content="System admin role cannot be deleted"
                placement="top">
                <el-button type="info" plain size="small" circle disabled>
                  <el-icon>
                    <Delete />
                  </el-icon>
                </el-button>
              </el-tooltip>
              <el-popconfirm v-else
                :title="`Delete role '${row.name}'? This will revoke all its user and permission assignments.`"
                confirm-button-text="Delete" cancel-button-text="Cancel" confirm-button-type="danger"
                @confirm="handleDeleteRole(row.id)">
                <template #reference>
                  <el-button type="danger" plain size="small" circle :disabled="!isOnline">
                    <el-icon>
                      <Delete />
                    </el-icon>
                  </el-button>
                </template>
              </el-popconfirm>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination Footer -->
      <div class="pagination-footer">
        <span class="total-text">Showing {{ pagedRoles.length }} of {{ filteredRoles.length }} roles</span>
        <el-pagination v-model:current-page="pagination.page" v-model:page-size="pagination.limit"
          :page-sizes="[10, 20, 50]" :total="filteredRoles.length" :layout="paginationLayout" :small="!isDesktop"
          :pager-count="isDesktop ? 7 : 5" background @size-change="handleSizeChange"
          @current-change="handlePageChange" />
      </div>
    </div>

    <!-- ================================================= -->
    <!-- DIALOG 1: CREATE / EDIT ROLE                      -->
    <!-- ================================================= -->
    <el-dialog v-model="roleDialogVisible" :title="isEditing ? `Edit Role: ${roleForm.name}` : 'Create New Role'"
      :width="isMobile ? '92%' : '600px'" destroy-on-close class="rbac-modal">
      <el-form ref="roleFormRef" :model="roleForm" :rules="roleRules" label-position="top">
        <el-form-item label="Role Name" prop="name">
          <el-input v-model="roleForm.name" placeholder="e.g. Manager, Finance, Warehouse"
            :disabled="isEditing && isDefaultAdmin" clearable tabindex="10" />
        </el-form-item>

        <el-form-item label="Description" prop="description">
          <el-input v-model="roleForm.description" type="textarea" :rows="2"
            placeholder="Briefly describe the responsibilities and scope of this role..." tabindex="11" />
        </el-form-item>

        <el-form-item label="Assigned Permissions">
          <div class="perm-picker-header">
            <el-input v-model="permSearchQuery" placeholder="Search permissions..." size="small" clearable
              class="perm-search-box">
              <template #prefix>
                <el-icon>
                  <Search />
                </el-icon>
              </template>
            </el-input>
            <div class="perm-picker-actions">
              <el-button size="small" link type="primary" :disabled="!isOnline" @click="selectAllPermissions">Select All</el-button>
              <el-divider direction="vertical" />
              <el-button size="small" link type="info" :disabled="!isOnline" @click="clearAllPermissions">Clear All</el-button>
            </div>
          </div>

          <div class="checkbox-group-wrapper">
            <el-checkbox-group v-model="roleForm.permission_ids" class="perm-checkbox-group">
              <el-checkbox v-for="perm in filteredPermissions" :key="perm.id" :value="perm.id"
                class="perm-checkbox-item">
                <div class="perm-checkbox-label">
                  <span class="slug">{{ perm.slug }}</span>
                  <span class="desc">{{ perm.resource }} &bull; {{ perm.action }}</span>
                </div>
              </el-checkbox>
            </el-checkbox-group>
            <div v-if="filteredPermissions.length === 0" class="no-perms-found">
              No permissions match the search
            </div>
          </div>
          <div class="selected-count-hint">
            {{ roleForm.permission_ids.length }} of {{ permissions.length }} permissions selected
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button tabindex="12" @click="roleDialogVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" :disabled="submitting || !isOnline" tabindex="13" @click="submitRoleForm">
          {{ isEditing ? 'Save Changes' : 'Create Role' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- ================================================= -->
    <!-- DIALOG 2: QUICK MANAGE ROLE PERMISSIONS           -->
    <!-- ================================================= -->
    <el-dialog v-model="permDialogVisible" :title="`Manage Permissions: ${activeRole?.name}`"
      :width="isMobile ? '92%' : '600px'" destroy-on-close class="rbac-modal">
      <div class="perm-dialog-body">
        <div class="perm-picker-header">
          <el-input v-model="quickPermSearch" placeholder="Search permissions..." size="small" clearable
            class="perm-search-box">
            <template #prefix>
              <el-icon>
                <Search />
              </el-icon>
            </template>
          </el-input>
          <div class="perm-picker-actions">
            <el-button size="small" link type="primary" :disabled="!isOnline" @click="quickSelectAll">Select All</el-button>
            <el-divider direction="vertical" />
            <el-button size="small" link type="info" :disabled="!isOnline" @click="quickClearAll">Clear All</el-button>
          </div>
        </div>

        <div class="checkbox-group-wrapper">
          <el-checkbox-group v-model="quickSelectedPermIds" class="perm-checkbox-group">
            <el-checkbox v-for="perm in filteredQuickPermissions" :key="perm.id" :value="perm.id"
              class="perm-checkbox-item">
              <div class="perm-checkbox-label">
                <span class="slug">{{ perm.slug }}</span>
                <span class="desc">{{ perm.resource }} &bull; {{ perm.action }}</span>
              </div>
            </el-checkbox>
          </el-checkbox-group>
          <div v-if="filteredQuickPermissions.length === 0" class="no-perms-found">
            No permissions match the search
          </div>
        </div>
        <div class="selected-count-hint">
          {{ quickSelectedPermIds.length }} of {{ permissions.length }} permissions selected
        </div>
      </div>

      <template #footer>
        <el-button @click="permDialogVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" :disabled="submitting || !isOnline" @click="submitQuickPermissions">
          Save Permissions
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, reactive, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useOnline } from '@vueuse/core'
import axios from 'axios'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import {
  Search,
  Refresh,
  Plus,
  Edit,
  Delete,
  Key,
} from '@element-plus/icons-vue'
import { rbacService } from '@/services/rbac.service'
import { useResponsive } from '@/composables/useResponsive'
import { useQuerySync } from '@/composables/useQuerySync'
import type { Role, Permission, RolePermission } from '@/types/rbac'

const emit = defineEmits<{
  (e: 'roles-changed'): void
}>()

const { isMobile, isDesktop } = useResponsive()
const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()
const isOnline = useOnline()

// State
const loading = ref(false)
const submitting = ref(false)
const roles = ref<Role[]>([])
const permissions = ref<Permission[]>([])
const rolePermissions = ref<RolePermission[]>([])

// Filters & Pagination
const searchQuery = ref(getQueryString('search', ''))
const permSearchQuery = ref('')
const quickPermSearch = ref('')

const pagination = reactive({
  page: getQueryNumber('page', 1) || 1,
  limit: getQueryNumber('limit', 10) || 10,
})

const pagedRoles = computed(() => {
  const start = (pagination.page - 1) * pagination.limit
  return filteredRoles.value.slice(start, start + pagination.limit)
})

const syncUrl = () => {
  syncQuery(
    {
      search: searchQuery.value,
      page: pagination.page,
      limit: pagination.limit,
    },
    {
      page: 1,
      limit: 10,
    }
  )
}

// Form Dialog State
const roleDialogVisible = ref(false)
const isEditing = ref(false)
const editingRoleId = ref<number | null>(null)
const roleFormRef = ref<FormInstance>()

const roleForm = reactive({
  name: '',
  description: '',
  permission_ids: [] as number[],
})

const isDefaultAdmin = computed(() => {
  return roleForm.name.toLowerCase() === 'admin'
})

const roleRules: FormRules = {
  name: [
    { required: true, message: 'Role name is required', trigger: 'blur' },
    { min: 2, message: 'Role name must be at least 2 characters', trigger: 'blur' },
  ],
}

// Quick Permissions Dialog State
const permDialogVisible = ref(false)
const activeRole = ref<Role | null>(null)
const quickSelectedPermIds = ref<number[]>([])

// Computed
const filteredRoles = computed(() => {
  if (!searchQuery.value.trim()) return roles.value
  const q = searchQuery.value.toLowerCase().trim()
  return roles.value.filter(
    (r) =>
      r.name.toLowerCase().includes(q) ||
      (r.description && r.description.toLowerCase().includes(q))
  )
})

const filteredPermissions = computed(() => {
  if (!permSearchQuery.value.trim()) return permissions.value
  const q = permSearchQuery.value.toLowerCase().trim()
  return permissions.value.filter(
    (p) =>
      p.slug.toLowerCase().includes(q) ||
      p.resource.toLowerCase().includes(q) ||
      p.action.toLowerCase().includes(q)
  )
})

const filteredQuickPermissions = computed(() => {
  if (!quickPermSearch.value.trim()) return permissions.value
  const q = quickPermSearch.value.toLowerCase().trim()
  return permissions.value.filter(
    (p) =>
      p.slug.toLowerCase().includes(q) ||
      p.resource.toLowerCase().includes(q) ||
      p.action.toLowerCase().includes(q)
  )
})

const getRolePermCount = (role: Role): number => {
  if (role.permissions && role.permissions.length > 0) {
    return role.permissions.length
  }
  return rolePermissions.value.filter((rp) => rp.role_id === role.id).length
}

const getErrorMessage = (err: unknown, fallback: string): string => {
  if (err && typeof err === 'object' && 'response' in err) {
    const res = (err as { response?: { data?: { message?: string } } }).response
    if (res?.data?.message) return res.data.message
  }
  if (err instanceof Error) return err.message
  return fallback
}

// Data fetching
let currentAbortController: AbortController | null = null

const fetchRolesAndPermissions = async () => {
  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController
  loading.value = true
  try {
    const [rolesRes, permsRes, rolePermsRes] = await Promise.all([
      rbacService.listRoles(controller.signal),
      rbacService.listPermissions(controller.signal),
      rbacService.listRolePermissions(undefined, undefined, controller.signal),
    ])
    if (rolesRes.data) roles.value = rolesRes.data
    if (permsRes.data) permissions.value = permsRes.data
    if (rolePermsRes.data) rolePermissions.value = rolePermsRes.data
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    ElMessage.error(getErrorMessage(err, 'Failed to fetch roles and permissions'))
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

const paginationLayout = computed(() => {
  const isSingle = filteredRoles.value.length <= pagination.limit
  if (isSingle) {
    return isMobile.value ? '' : 'sizes'
  }
  return isMobile.value ? 'prev, pager, next' : (isDesktop.value ? 'sizes, prev, pager, next, jumper' : 'sizes, prev, pager, next')
})

const handleFilter = () => {
  pagination.page = 1
  syncUrl()
}

const handlePageChange = (newPage: number) => {
  pagination.page = newPage
  syncUrl()
}

const handleSizeChange = (newLimit: number) => {
  pagination.limit = newLimit
  pagination.page = 1
  syncUrl()
}

watch(
  () => [route.query.search, route.query.page, route.query.limit],
  () => {
    const s = getQueryString('search', '')
    const p = getQueryNumber('page', 1) || 1
    const l = getQueryNumber('limit', 10) || 10
    if (searchQuery.value !== s || pagination.page !== p || pagination.limit !== l) {
      searchQuery.value = s
      pagination.page = p
      pagination.limit = l
    }
  }
)

// Dialog openers
const openCreateDialog = () => {
  isEditing.value = false
  editingRoleId.value = null
  roleForm.name = ''
  roleForm.description = ''
  roleForm.permission_ids = []
  permSearchQuery.value = ''
  roleDialogVisible.value = true
}

const openEditDialog = (role: Role) => {
  isEditing.value = true
  editingRoleId.value = role.id
  roleForm.name = role.name
  roleForm.description = role.description || ''
  // Pre-fill existing permissions assigned to this role (prefer role.permissions)
  const assignedPermIds = role.permissions && role.permissions.length > 0
    ? role.permissions.map((p) => p.id)
    : rolePermissions.value
      .filter((rp) => rp.role_id === role.id)
      .map((rp) => rp.permission_id)
  roleForm.permission_ids = [...assignedPermIds]
  permSearchQuery.value = ''
  roleDialogVisible.value = true
}

const openPermissionsDialog = (role: Role) => {
  activeRole.value = role
  quickPermSearch.value = ''
  const assignedPermIds = role.permissions && role.permissions.length > 0
    ? role.permissions.map((p) => p.id)
    : rolePermissions.value
      .filter((rp) => rp.role_id === role.id)
      .map((rp) => rp.permission_id)
  quickSelectedPermIds.value = [...assignedPermIds]
  permDialogVisible.value = true
}

// Permission selection helpers
const selectAllPermissions = () => {
  roleForm.permission_ids = permissions.value.map((p) => p.id)
}

const clearAllPermissions = () => {
  roleForm.permission_ids = []
}

const quickSelectAll = () => {
  quickSelectedPermIds.value = permissions.value.map((p) => p.id)
}

const quickClearAll = () => {
  quickSelectedPermIds.value = []
}

// Submit Create / Edit
const submitRoleForm = async () => {
  if (!roleFormRef.value) return
  await roleFormRef.value.validate(async (valid, invalidFields) => {
    if (!valid) {
      if (invalidFields) {
        const firstField = Object.keys(invalidFields)[0]
        nextTick(() => {
          const el = document.querySelector(`[prop="${firstField}"] input, [prop="${firstField}"] textarea, [name="${firstField}"]`) as HTMLElement | null
          if (el) {
            el.focus()
            el.scrollIntoView({ behavior: 'smooth', block: 'center' })
          }
        })
      }
      return
    }
    submitting.value = true
    try {
      if (isEditing.value && editingRoleId.value) {
        const res = await rbacService.updateRole(editingRoleId.value, {
          name: roleForm.name.trim(),
          description: roleForm.description.trim(),
          permission_ids: roleForm.permission_ids,
        })
        if (res.data) {
          const updatedRole = res.data
          const idx = roles.value.findIndex((r) => r.id === updatedRole.id)
          if (idx !== -1) {
            roles.value[idx] = updatedRole
          }
          // Synchronize rolePermissions cache for this role
          rolePermissions.value = [
            ...rolePermissions.value.filter((rp) => rp.role_id !== updatedRole.id),
            ...(updatedRole.permissions || []).map((p) => ({
              role_id: updatedRole.id,
              permission_id: p.id,
              permission: p,
              created_at: new Date().toISOString(),
            })),
          ]
        }
        ElMessage.success(`Role '${roleForm.name}' updated successfully`)
      } else {
        const res = await rbacService.createRole({
          name: roleForm.name.trim(),
          description: roleForm.description.trim(),
          permission_ids: roleForm.permission_ids,
        })
        if (res.data) {
          const createdRole = res.data
          roles.value.unshift(createdRole)
          rolePermissions.value = [
            ...rolePermissions.value,
            ...(createdRole.permissions || []).map((p) => ({
              role_id: createdRole.id,
              permission_id: p.id,
              permission: p,
              created_at: new Date().toISOString(),
            })),
          ]
        }
        ElMessage.success(`Role '${roleForm.name}' created successfully`)
      }
      roleDialogVisible.value = false
      await fetchRolesAndPermissions()
      emit('roles-changed')
    } catch (err: unknown) {
      ElMessage.error(getErrorMessage(err, 'Failed to save role'))
    } finally {
      submitting.value = false
    }
  })
}

// Quick Permissions Submit
const submitQuickPermissions = async () => {
  if (!activeRole.value) return
  submitting.value = true
  const roleId = activeRole.value.id
  try {
    const res = await rbacService.syncRolePermissions({
      role_id: roleId,
      permission_ids: quickSelectedPermIds.value,
    })
    if (res.data) {
      // Update permissions in activeRole and roles list
      const permMap = new Map(permissions.value.map((p) => [p.id, p]))
      const updatedPerms = quickSelectedPermIds.value
        .map((pid) => permMap.get(pid))
        .filter((p): p is Permission => !!p)

      // Update rolePermissions cache
      rolePermissions.value = [
        ...rolePermissions.value.filter((rp) => rp.role_id !== roleId),
        ...updatedPerms.map((p) => ({
          role_id: roleId,
          permission_id: p.id,
          permission: p,
          created_at: new Date().toISOString(),
        })),
      ]

      const roleIdx = roles.value.findIndex((r) => r.id === roleId)
      if (roleIdx !== -1) {
        roles.value[roleIdx].permissions = updatedPerms
      }
      if (activeRole.value) {
        activeRole.value.permissions = updatedPerms
      }
    }
    ElMessage.success(`Permissions synchronized for '${activeRole.value.name}'`)
    permDialogVisible.value = false
    await fetchRolesAndPermissions()
    emit('roles-changed')
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to sync permissions'))
  } finally {
    submitting.value = false
  }
}

// Delete Role
const handleDeleteRole = async (roleId: number) => {
  try {
    await rbacService.deleteRole(roleId)
    ElMessage.success('Role deleted successfully')
    await fetchRolesAndPermissions()
    emit('roles-changed')
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to delete role'))
  }
}

onMounted(() => {
  fetchRolesAndPermissions()
})

onUnmounted(() => {
  if (currentAbortController) currentAbortController.abort()
})

defineExpose({
  fetchRolesAndPermissions,
})
</script>

<style scoped>
.role-management {
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
}

.glass-panel {
  background: var(--bg-card);
  backdrop-filter: blur(12px);
  border: 1px solid var(--border-color);
  border-radius: 12px;
  box-shadow: 0 8px 32px 0 rgba(0, 0, 0, 0.05);
}

.filter-panel {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 1rem 1.5rem;
  gap: 1rem;
}

.filter-left {
  display: flex;
  gap: 1rem;
  flex-wrap: wrap;
  align-items: center;
}

.filter-right {
  display: flex;
  align-items: center;
}

.search-input {
  width: 280px;
}

.add-btn {
  background: linear-gradient(135deg, var(--el-color-primary), #6366f1);
  border: none;
  font-weight: 500;
  box-shadow: 0 4px 12px rgba(99, 102, 241, 0.25);
  transition: all 0.3s ease;
}

.add-btn:hover {
  transform: translateY(-1px);
  box-shadow: 0 6px 16px rgba(99, 102, 241, 0.35);
}

.table-panel {
  padding: 1.25rem;
  overflow: hidden;
}

.role-name-cell {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.role-badge {
  font-weight: 600;
  letter-spacing: 0.02em;
}

.role-id {
  font-family: ui-monospace, monospace;
  font-size: 0.8rem;
  color: var(--el-text-color-secondary);
}

.desc-text {
  color: var(--el-text-color-regular);
  font-size: 0.88rem;
}

.text-muted {
  color: var(--el-text-color-placeholder);
  font-size: 0.82rem;
  font-style: italic;
}

.perm-count-badge {
  font-weight: 500;
}

.action-buttons {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
}

.perm-picker-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 0.5rem;
  gap: 0.5rem;
}

.perm-search-box {
  max-width: 220px;
}

.perm-picker-actions {
  display: flex;
  align-items: center;
}

.checkbox-group-wrapper {
  max-height: 260px;
  overflow-y: auto;
  padding: 0.5rem;
  border: 1px solid var(--border-color);
  border-radius: 8px;
  background: var(--bg-box);
  width: 100%;
}

.perm-checkbox-group {
  display: flex;
  flex-direction: column;
  gap: 0.4rem;
}

.perm-checkbox-item {
  margin-right: 0 !important;
  display: flex;
  align-items: flex-start;
  padding: 0.35rem 0.5rem;
  border-radius: 6px;
  transition: background 0.2s ease;
}

.perm-checkbox-item:hover {
  background: var(--el-fill-color-light);
}

.perm-checkbox-label {
  display: flex;
  flex-direction: column;
  margin-left: 0.5rem;
}

.perm-checkbox-label .slug {
  font-weight: 600;
  font-size: 0.88rem;
}

.perm-checkbox-label .desc {
  font-size: 0.78rem;
  color: var(--el-text-color-secondary);
}

.no-perms-found {
  text-align: center;
  padding: 1.5rem;
  color: var(--el-text-color-placeholder);
  font-size: 0.85rem;
}

.selected-count-hint {
  font-size: 0.8rem;
  color: var(--el-text-color-secondary);
  margin-top: 0.35rem;
}

:deep(.rbac-modal .el-dialog__body) {
  padding-top: 0.75rem;
}

.pagination-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--border-color);
  flex-wrap: wrap;
  gap: 12px;
}

.total-text {
  font-size: 13px;
  color: var(--text-secondary);
}

@media (max-width: 767px) {
  .filter-panel {
    flex-direction: column;
    align-items: stretch;
    padding: 1rem;
    gap: 0.75rem;
  }

  .filter-left,
  .filter-right {
    flex-direction: column;
    align-items: stretch;
    width: 100%;
    gap: 0.5rem;
  }

  .search-input {
    width: 100% !important;
  }

  .filter-left .el-button,
  .filter-right .el-button {
    width: 100%;
  }

  .table-panel {
    padding: 0.5rem;
  }

  .pagination-footer {
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }
}
</style>
