<template>
  <div class="user-management">
    <!-- Filter & Action Header -->
    <div class="glass-panel filter-panel">
      <div class="filter-left">
        <el-input v-model="filter.search" placeholder="Search username or name..." clearable class="search-input"
          tabindex="1" @clear="handleSearch" @keyup.enter="handleSearch">
          <template #prefix>
            <el-icon>
              <Search />
            </el-icon>
          </template>
        </el-input>

        <el-select v-model="filter.role" placeholder="Filter by Role" clearable class="role-select" tabindex="2"
          @change="handleSearch">
          <el-option label="All System Roles" value="" />
          <el-option v-for="r in rolesList" :key="r.id" :label="r.name" :value="r.name.toLowerCase()" />
        </el-select>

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

      <div class="filter-right">
        <el-button v-if="canCreate('user_login')" type="primary" class="add-btn" :disabled="!isOnline" tabindex="5" @click="openCreateDialog">
          <el-icon>
            <Plus />
          </el-icon>&nbsp;New User
        </el-button>
      </div>
    </div>

    <!-- Users Data Table Panel -->
    <div class="glass-panel table-panel">
      <el-table v-loading="loading" :data="users" style="width: 100%"
        empty-text="No users found matching the search criteria" class="custom-table">
        <el-table-column v-if="!isMobile" type="index"
          :index="(i: number) => (pagination.page - 1) * pagination.limit + i + 1" label="No." width="65"
          align="center" />

        <el-table-column prop="username" label="User Account" min-width="220">
          <template #default="{ row }">
            <div class="name-cell">
              <div class="avatar-icon">
                <el-icon>
                  <User />
                </el-icon>
              </div>
              <div class="name-info">
                <span class="client-name">{{ row.username }}</span>
                <span class="meta-sub">{{ row.full_name || 'No display name' }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column prop="role" label="Base Role" width="130" align="center">
          <template #default="{ row }">
            <el-tag effect="plain" round size="small">
              {{ row.role }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="Assigned Roles" min-width="220">
          <template #default="{ row }">
            <div v-if="row.roles && row.roles.length > 0" class="roles-tag-group">
              <el-tag v-for="r in row.roles" :key="r.id" effect="dark" type="warning" round size="small"
                class="role-pill">
                {{ r.name }}
              </el-tag>
            </div>
            <span v-else class="text-muted">No roles assigned</span>
          </template>
        </el-table-column>

        <el-table-column prop="is_active" label="Status" width="110" align="center">
          <template #default="{ row }">
            <el-tag :type="row.is_active ? 'success' : 'danger'" effect="dark" round size="small">
              {{ row.is_active ? 'Active' : 'Inactive' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column prop="created_at" label="Created At" width="170">
          <template #default="{ row }">
            <span class="date-text">{{ formatDate(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canUpdate('user_login') || canDelete('user_login')" label="Actions" width="190"
          align="center" :fixed="isDesktop ? 'right' : false">
          <template #default="{ row }">
            <div class="action-buttons">
              <!-- Quick Assign Role -->
              <el-tooltip v-if="canUpdate('user_login')" content="Assign / Manage Roles" placement="top">
                <el-button type="warning" plain size="small" circle @click="openAssignRolesDialog(row)">
                  <el-icon>
                    <Key />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <!-- Edit User -->
              <el-tooltip v-if="canUpdate('user_login')" content="Edit Account" placement="top">
                <el-button type="primary" plain size="small" circle @click="openEditDialog(row)">
                  <el-icon>
                    <Edit />
                  </el-icon>
                </el-button>
              </el-tooltip>

              <!-- Delete User -->
              <template v-if="canDelete('user_login')">
                <el-tooltip v-if="row.username.toLowerCase() === 'admin'" content="System admin cannot be deleted"
                  placement="top">
                  <el-button type="info" plain size="small" circle disabled>
                    <el-icon>
                      <Delete />
                    </el-icon>
                  </el-button>
                </el-tooltip>
                <el-popconfirm v-else :title="`Delete user account '${row.username}'?`" confirm-button-text="Delete"
                  cancel-button-text="Cancel" confirm-button-type="danger" @confirm="handleDeleteUser(row.id)">
                  <template #reference>
                    <el-button type="danger" plain size="small" circle :disabled="!isOnline">
                      <el-icon>
                        <Delete />
                      </el-icon>
                    </el-button>
                  </template>
                </el-popconfirm>
              </template>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Pagination Footer -->
      <div class="pagination-footer">
        <span class="total-text">Showing {{ users.length }} of {{ pagination.total }} users</span>
        <el-pagination v-model:current-page="pagination.page" v-model:page-size="pagination.limit"
          :page-sizes="[10, 20, 50]" :total="pagination.total" :layout="paginationLayout" :small="!isDesktop"
          :pager-count="isDesktop ? 7 : 5" background @size-change="handleSizeChange"
          @current-change="handlePageChange" />
      </div>
    </div>

    <!-- ================================================= -->
    <!-- DIALOG 1: CREATE USER                             -->
    <!-- ================================================= -->
    <el-dialog v-model="createDialogVisible" title="Create New User Account" :width="isMobile ? '92%' : '560px'"
      destroy-on-close class="rbac-modal">
      <el-form ref="createFormRef" :model="createForm" :rules="userRules" label-position="top">
        <el-form-item label="Username" prop="username">
          <el-input v-model="createForm.username" placeholder="e.g. jdoe (min. 3 characters)" clearable tabindex="10" />
        </el-form-item>

        <el-form-item label="Full Name" prop="full_name">
          <el-input v-model="createForm.full_name" placeholder="e.g. John Doe" clearable tabindex="11" />
        </el-form-item>

        <el-form-item label="Password" prop="password">
          <el-input v-model="createForm.password" type="password" show-password
            placeholder="Enter secure initial password (min. 6 characters)" tabindex="12" />
        </el-form-item>

        <el-row :gutter="16">
          <el-col :span="isMobile ? 24 : 12">
            <el-form-item label="Base Role" prop="role">
              <el-input v-model="createForm.role" placeholder="e.g. user, operator, manager" tabindex="13" />
            </el-form-item>
          </el-col>
          <el-col :span="isMobile ? 24 : 12">
            <el-form-item label="Account Active">
              <el-switch v-model="createForm.is_active" active-text="Active" inactive-text="Disabled" tabindex="14" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="Assign RBAC Roles">
          <div class="checkbox-roles-box">
            <el-checkbox-group v-model="createForm.role_ids">
              <el-checkbox v-for="r in rolesList" :key="r.id" :value="r.id" class="role-checkbox-item">
                <span class="role-name-bold">{{ r.name }}</span>
                <span v-if="r.description" class="role-desc-sub"> — {{ r.description }}</span>
              </el-checkbox>
            </el-checkbox-group>
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button tabindex="15" @click="createDialogVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" :disabled="submitting || !isOnline" tabindex="16" @click="submitCreateUser">
          Create Account
        </el-button>
      </template>
    </el-dialog>

    <!-- ================================================= -->
    <!-- DIALOG 2: EDIT USER                               -->
    <!-- ================================================= -->
    <el-dialog v-model="editDialogVisible" :title="`Edit User: ${selectedUser?.username}`"
      :width="isMobile ? '92%' : '560px'" destroy-on-close class="rbac-modal">
      <el-form ref="editFormRef" :model="editForm" :rules="editRules" label-position="top">
        <el-form-item label="Username">
          <el-input :model-value="selectedUser?.username" disabled />
        </el-form-item>

        <el-form-item label="Full Name" prop="full_name">
          <el-input v-model="editForm.full_name" placeholder="Enter full name" clearable tabindex="20" />
        </el-form-item>

        <el-form-item label="Reset Password (optional)" prop="password">
          <el-input v-model="editForm.password" type="password" show-password
            placeholder="Leave blank to retain current password" tabindex="21" />
        </el-form-item>

        <el-row :gutter="16">
          <el-col :span="isMobile ? 24 : 12">
            <el-form-item label="Base Role" prop="role">
              <el-input v-model="editForm.role" placeholder="e.g. user, operator" tabindex="22" />
            </el-form-item>
          </el-col>
          <el-col :span="isMobile ? 24 : 12">
            <el-form-item label="Account Active">
              <el-switch v-model="editForm.is_active" active-text="Active" inactive-text="Disabled" tabindex="23" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item label="Assigned Roles">
          <div class="checkbox-roles-box">
            <el-checkbox-group v-model="editForm.role_ids">
              <el-checkbox v-for="r in rolesList" :key="r.id" :value="r.id" class="role-checkbox-item">
                <span class="role-name-bold">{{ r.name }}</span>
                <span v-if="r.description" class="role-desc-sub"> — {{ r.description }}</span>
              </el-checkbox>
            </el-checkbox-group>
          </div>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button tabindex="24" @click="editDialogVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" :disabled="submitting || !isOnline" tabindex="25" @click="submitUpdateUser">
          Save Changes
        </el-button>
      </template>
    </el-dialog>

    <!-- ================================================= -->
    <!-- DIALOG 3: ASSIGN ROLES PER USER                   -->
    <!-- ================================================= -->
    <el-dialog v-model="assignRolesDialogVisible" :title="`Assign Roles: ${selectedUser?.username}`"
      :width="isMobile ? '92%' : '520px'" destroy-on-close class="rbac-modal">
      <div class="assign-role-intro">
        <p class="subtitle">Select all roles to grant to <strong>{{ selectedUser?.username }}</strong>:</p>
      </div>

      <div class="checkbox-roles-box modal-expanded">
        <el-checkbox-group v-model="assignRoleIDs">
          <el-checkbox v-for="r in rolesList" :key="r.id" :value="r.id" class="role-checkbox-item">
            <div class="role-checkbox-content">
              <span class="role-name-bold">{{ r.name }}</span>
              <span class="role-desc-sub">{{ r.description || 'No role description available' }}</span>
            </div>
          </el-checkbox>
        </el-checkbox-group>
      </div>

      <template #footer>
        <el-button @click="assignRolesDialogVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" :disabled="submitting || !isOnline" @click="submitAssignRoles">
          Save Roles
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useOnline } from '@vueuse/core'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import {
  User,
  Plus,
  Edit,
  Delete,
  Search,
  Filter,
  Refresh,
  Key,
} from '@element-plus/icons-vue'
import { userService, rbacService } from '@/services'
import { useResponsive } from '@/composables/useResponsive'
import { usePermissions } from '@/composables/usePermissions'
import { useQuerySync } from '@/composables/useQuerySync'
import type { UserItem, Role, CreateUserPayload, UpdateUserPayload } from '@/types/rbac'
import axios from 'axios'

const { isMobile, isDesktop } = useResponsive()
const { canCreate, canUpdate, canDelete } = usePermissions()
const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()
const isOnline = useOnline()

const users = ref<UserItem[]>([])
const rolesList = ref<Role[]>([])
const loading = ref(false)
const submitting = ref(false)

const filter = reactive({
  search: getQueryString('search', ''),
  role: getQueryString('role', ''),
})

const pagination = reactive({
  page: getQueryNumber('page', 1) || 1,
  limit: getQueryNumber('limit', 10) || 10,
  total: 0,
})

const syncUrl = () => {
  syncQuery(
    {
      search: filter.search,
      role: filter.role,
      page: pagination.page,
      limit: pagination.limit,
    },
    {
      page: 1,
      limit: 10,
    }
  )
}

// Dialog states
const createDialogVisible = ref(false)
const editDialogVisible = ref(false)
const assignRolesDialogVisible = ref(false)
const selectedUser = ref<UserItem | null>(null)

// Forms
const createFormRef = ref<FormInstance>()
const createForm = reactive<CreateUserPayload>({
  username: '',
  password: '',
  full_name: '',
  role: 'user',
  is_active: true,
  role_ids: [],
})

const editFormRef = ref<FormInstance>()
const editForm = reactive<{
  full_name: string
  password?: string
  role: string
  is_active: boolean
  role_ids: number[]
}>({
  full_name: '',
  password: '',
  role: 'user',
  is_active: true,
  role_ids: [],
})

const assignRoleIDs = ref<number[]>([])

// Form rules
const userRules: FormRules = {
  username: [
    { required: true, message: 'Username is required', trigger: 'blur' },
    { min: 3, max: 64, message: 'Username must be between 3 and 64 characters', trigger: 'blur' },
  ],
  password: [
    { required: true, message: 'Password is required', trigger: 'blur' },
    { min: 6, max: 72, message: 'Password must be at least 6 characters', trigger: 'blur' },
  ],
}

const editRules: FormRules = {
  password: [
    { min: 6, max: 72, message: 'Password must be at least 6 characters if provided', trigger: 'blur' },
  ],
}

const formatDate = (isoStr?: string) => {
  if (!isoStr) return '-'
  try {
    return new Date(isoStr).toLocaleDateString(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  } catch {
    return isoStr
  }
}

// Fetch lookups
let currentAbortController: AbortController | null = null
let rolesLookupAbortController: AbortController | null = null

const fetchRolesLookup = async () => {
  if (rolesLookupAbortController) {
    rolesLookupAbortController.abort()
  }
  rolesLookupAbortController = new AbortController()
  const controller = rolesLookupAbortController
  try {
    const res = await rbacService.listRoles(controller.signal)
    if (res.data) {
      rolesList.value = res.data
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    // Ignore error silently
  }
}

// Fetch users
const fetchUsers = async () => {
  if (currentAbortController) {
    currentAbortController.abort()
  }
  currentAbortController = new AbortController()
  const controller = currentAbortController
  loading.value = true
  try {
    const res = await userService.list(
      pagination.page,
      pagination.limit,
      filter.search,
      filter.role,
      controller.signal
    )
    if (res.data) {
      users.value = (Array.isArray(res.data) ? res.data : (res.data as any).items || (res.data as any).data) || []
      pagination.total = res.pagination?.total ?? (res.data as any)?.total ?? 0
      pagination.page = res.pagination?.page ?? (res.data as any)?.page ?? 1
      pagination.limit = res.pagination?.limit ?? (res.data as any)?.limit ?? 10
    }
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    const msg = axios.isAxiosError(err) ? err.response?.data?.message : undefined
    ElMessage.error(msg || 'Failed to fetch users')
  } finally {
    if (currentAbortController === controller) {
      loading.value = false
    }
  }
}

const handleSearch = () => {
  pagination.page = 1
  syncUrl()
  fetchUsers()
}

const resetFilter = () => {
  filter.search = ''
  filter.role = ''
  pagination.page = 1
  syncUrl()
  fetchUsers()
}

const paginationLayout = computed(() => {
  const isSingle = pagination.total <= pagination.limit
  if (isSingle) {
    return isMobile.value ? '' : 'sizes'
  }
  return isMobile.value ? 'prev, pager, next' : (isDesktop.value ? 'sizes, prev, pager, next, jumper' : 'sizes, prev, pager, next')
})

const handlePageChange = (newPage: number) => {
  pagination.page = newPage
  syncUrl()
  fetchUsers()
}

const handleSizeChange = (newLimit: number) => {
  pagination.limit = newLimit
  pagination.page = 1
  syncUrl()
  fetchUsers()
}

watch(
  () => [route.query.search, route.query.role, route.query.page, route.query.limit],
  () => {
    const s = getQueryString('search', '')
    const r = getQueryString('role', '')
    const p = getQueryNumber('page', 1) || 1
    const l = getQueryNumber('limit', 10) || 10
    if (filter.search !== s || filter.role !== r || pagination.page !== p || pagination.limit !== l) {
      filter.search = s
      filter.role = r
      pagination.page = p
      pagination.limit = l
      fetchUsers()
    }
  }
)

// Open modals
const openCreateDialog = () => {
  createForm.username = ''
  createForm.password = ''
  createForm.full_name = ''
  createForm.role = 'user'
  createForm.is_active = true
  createForm.role_ids = []
  createDialogVisible.value = true
}

const openEditDialog = (user: UserItem) => {
  selectedUser.value = user
  editForm.full_name = user.full_name || ''
  editForm.password = ''
  editForm.role = user.role || 'user'
  editForm.is_active = user.is_active
  editForm.role_ids = user.roles ? user.roles.map((r) => r.id) : []
  editDialogVisible.value = true
}

const openAssignRolesDialog = (user: UserItem) => {
  selectedUser.value = user
  assignRoleIDs.value = user.roles ? user.roles.map((r) => r.id) : []
  assignRolesDialogVisible.value = true
}

// Submit Create User
const submitCreateUser = async () => {
  if (!createFormRef.value) return
  await createFormRef.value.validate(async (valid, invalidFields) => {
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
    submitting.value = true
    try {
      await userService.create(createForm)
      ElMessage.success('User account created successfully')
      createDialogVisible.value = false
      fetchUsers()
    } catch (err: unknown) {
      let msg = 'Failed to create user'
      let errorField = ''
      if (axios.isAxiosError(err)) {
        const data = err.response?.data
        if (data?.errors && typeof data.errors === 'object') {
          const entries = Object.entries(data.errors)
          if (entries.length > 0) {
            errorField = entries[0][0]
            const firstErr = entries[0][1]
            msg = Array.isArray(firstErr) ? firstErr[0] : String(firstErr)
          }
        } else if (data?.message) {
          msg = data.message
        }
      }
      ElMessage.error(msg)
      if (errorField) {
        nextTick(() => {
          const el = document.querySelector(`[prop="${errorField}"] input, [prop="${errorField}"] select, [name="${errorField}"]`) as HTMLElement | null
          if (el) {
            el.focus()
            el.scrollIntoView({ behavior: 'smooth', block: 'center' })
          }
        })
      }
    } finally {
      submitting.value = false
    }
  })
}

// Submit Update User
const submitUpdateUser = async () => {
  if (!selectedUser.value || !editFormRef.value) return
  const userId = selectedUser.value.id
  await editFormRef.value.validate(async (valid, invalidFields) => {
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
    submitting.value = true
    try {
      const payload: UpdateUserPayload = {
        full_name: editForm.full_name,
        role: editForm.role,
        is_active: editForm.is_active,
        role_ids: editForm.role_ids,
      }
      if (editForm.password && editForm.password.trim() !== '') {
        payload.password = editForm.password
      }
      await userService.update(userId, payload)
      ElMessage.success('User account updated successfully')
      editDialogVisible.value = false
      fetchUsers()
    } catch (err: unknown) {
      let msg = 'Failed to update user'
      let errorField = ''
      if (axios.isAxiosError(err)) {
        const data = err.response?.data
        if (data?.errors && typeof data.errors === 'object') {
          const entries = Object.entries(data.errors)
          if (entries.length > 0) {
            errorField = entries[0][0]
            const firstErr = entries[0][1]
            msg = Array.isArray(firstErr) ? firstErr[0] : String(firstErr)
          }
        } else if (data?.message) {
          msg = data.message
        }
      }
      ElMessage.error(msg)
      if (errorField) {
        nextTick(() => {
          const el = document.querySelector(`[prop="${errorField}"] input, [prop="${errorField}"] select, [name="${errorField}"]`) as HTMLElement | null
          if (el) {
            el.focus()
            el.scrollIntoView({ behavior: 'smooth', block: 'center' })
          }
        })
      }
    } finally {
      submitting.value = false
    }
  })
}

// Submit Assign Roles
const submitAssignRoles = async () => {
  if (!selectedUser.value) return
  submitting.value = true
  try {
    await userService.assignRoles(selectedUser.value.id, assignRoleIDs.value)
    ElMessage.success('Roles assigned to user successfully')
    assignRolesDialogVisible.value = false
    fetchUsers()
  } catch (err: unknown) {
    const msg = axios.isAxiosError(err) ? err.response?.data?.message : undefined
    ElMessage.error(msg || 'Failed to assign roles')
  } finally {
    submitting.value = false
  }
}

// Delete user
const handleDeleteUser = async (id: number) => {
  try {
    await userService.delete(id)
    ElMessage.success('User account deleted successfully')
    fetchUsers()
  } catch (err: unknown) {
    const msg = axios.isAxiosError(err) ? err.response?.data?.message : undefined
    ElMessage.error(msg || 'Failed to delete user')
  }
}

onMounted(() => {
  fetchRolesLookup()
  fetchUsers()
})

onUnmounted(() => {
  if (currentAbortController) currentAbortController.abort()
  if (rolesLookupAbortController) rolesLookupAbortController.abort()
})
</script>

<style scoped>
.user-management {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.filter-panel {
  padding: 16px 24px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 16px;
}

.filter-left,
.filter-right {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.search-input {
  width: 260px;
}

.role-select {
  width: 180px;
}

.add-btn {
  background: linear-gradient(135deg, #3b82f6, #6366f1);
  border: none;
  font-weight: 600;
  box-shadow: 0 4px 12px rgba(59, 130, 246, 0.3);
}

.table-panel {
  padding: 24px;
  border-radius: var(--card-radius);
}

.id-badge {
  font-family: var(--font-mono);
  font-weight: 700;
  color: var(--accent-primary);
  background: rgba(99, 102, 241, 0.1);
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
  background: rgba(99, 102, 241, 0.12);
  color: var(--accent-primary);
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
  color: var(--text-primary);
}

.meta-sub {
  font-size: 12px;
  color: var(--text-secondary);
}

.roles-tag-group {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.role-pill {
  font-weight: 600;
  font-size: 11px;
}

.date-text {
  font-size: 12px;
  color: var(--text-secondary);
}

.action-buttons {
  display: flex;
  gap: 8px;
  justify-content: center;
  flex-wrap: wrap;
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
  color: var(--text-secondary);
}

.checkbox-roles-box {
  max-height: 200px;
  overflow-y: auto;
  padding: 10px 14px;
  border: 1px solid var(--border-color);
  border-radius: 8px;
  background: var(--bg-box);
  width: 100%;
}

.checkbox-roles-box.modal-expanded {
  max-height: 260px;
}

.role-checkbox-item {
  display: flex;
  align-items: center;
  margin-bottom: 6px;
  margin-right: 0 !important;
  width: 100%;
}

.role-checkbox-content {
  display: flex;
  flex-direction: column;
  margin-left: 6px;
}

.role-name-bold {
  font-weight: 600;
  color: var(--text-primary);
}

.role-desc-sub {
  font-size: 12px;
  color: var(--text-secondary);
}

.assign-role-intro .subtitle {
  font-size: 13px;
  color: var(--text-secondary);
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

  .filter-right {
    width: 100%;
  }

  .search-input,
  .role-select {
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
</style>
