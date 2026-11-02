<template>
  <div class="rbac-management">
    <!-- Sub-tab Navigation -->
    <div class="glass-panel rbac-header-tabs">
      <el-radio-group v-model="activeSection" :size="isMobile ? 'default' : 'large'" class="section-switch">
        <el-radio-button v-if="canAccessUserManagement" value="users">
          <el-icon>
            <User />
          </el-icon>
          <span>User Management</span>
        </el-radio-button>
        <el-radio-button value="roles">
          <el-icon>
            <Management />
          </el-icon>
          <span>Roles</span>
        </el-radio-button>
        <el-radio-button value="role_permissions">
          <el-icon>
            <Key />
          </el-icon>
          <span>Role Permissions</span>
        </el-radio-button>
        <!-- <el-radio-button value="user_roles">
          <el-icon>
            <Avatar />
          </el-icon>
          <span>User Roles</span>
        </el-radio-button> -->
      </el-radio-group>
    </div>

    <!-- ========================================== -->
    <!-- SECTION: ROLE MANAGEMENT                   -->
    <!-- ========================================== -->
    <div v-if="activeSection === 'roles'" class="section-content">
      <RoleManagement @roles-changed="onRolesChanged" />
    </div>

    <!-- ========================================== -->
    <!-- SECTION 0: USER MANAGEMENT                 -->
    <!-- ========================================== -->
    <div v-if="activeSection === 'users' && canAccessUserManagement" class="section-content">
      <UserManagement />
    </div>

    <!-- ========================================== -->
    <!-- SECTION 1: ROLE PERMISSIONS               -->
    <!-- ========================================== -->
    <div v-if="activeSection === 'role_permissions'" class="section-content">
      <!-- Filter & Action Bar -->
      <div class="glass-panel filter-panel">
        <div class="filter-left">
          <el-select v-model="selectedRoleFilter" placeholder="Filter by Role" clearable class="role-select"
            @change="handleRoleFilterChange">
            <el-option v-for="role in roles" :key="role.id" :label="role.name" :value="role.id" />
          </el-select>

          <el-button plain @click="fetchRolePermissions">
            <el-icon>
              <Refresh />
            </el-icon> Refresh
          </el-button>
        </div>

        <div class="filter-right">
          <el-button type="primary" plain @click="openSyncRolePermDialog">
            <el-icon>
              <Setting />
            </el-icon> Batch Sync Role
          </el-button>
          <el-button type="primary" @click="openAssignRolePermDialog">
            <el-icon>
              <Plus />
            </el-icon> Assign Permission
          </el-button>
        </div>
      </div>

      <!-- Data Table -->
      <div class="glass-panel table-panel">
        <el-table v-loading="loadingRolePerms" :data="pagedRolePermissions" style="width: 100%"
          empty-text="No role-permission mappings found" class="custom-table">
          <el-table-column v-if="!isMobile" type="index" :index="(i: number) => (rolePermPagination.page - 1) * rolePermPagination.limit + i + 1" label="No." width="60" align="center" />
          <el-table-column label="Role" min-width="160">
            <template #default="{ row }">
              <el-tag effect="dark" type="primary" round class="role-badge">
                {{ getRoleName(row.role_id) }}
              </el-tag>
            </template>
          </el-table-column>

          <el-table-column label="Permission Slug" min-width="180">
            <template #default="{ row }">
              <span class="mono-slug">{{ getPermSlug(row.permission_id) }}</span>
            </template>
          </el-table-column>

          <el-table-column label="Resource" width="140">
            <template #default="{ row }">
              <el-tag size="small" type="info" effect="plain">
                {{ getPermResource(row.permission_id) }}
              </el-tag>
            </template>
          </el-table-column>

          <el-table-column label="Action" width="140">
            <template #default="{ row }">
              <el-tag size="small" type="success" effect="plain">
                {{ getPermAction(row.permission_id) }}
              </el-tag>
            </template>
          </el-table-column>

          <el-table-column label="Assigned At" width="180">
            <template #default="{ row }">
              <span class="date-text">{{ formatDate(row.created_at) }}</span>
            </template>
          </el-table-column>

          <el-table-column label="Action" width="100" align="center" :fixed="isDesktop ? 'right' : false">
            <template #default="{ row }">
              <el-popconfirm title="Revoke this permission from the role?" confirm-button-text="Revoke"
                cancel-button-text="Cancel" confirm-button-type="danger"
                @confirm="deleteRolePermission(row.role_id, row.permission_id)">
                <template #reference>
                  <el-button type="danger" text size="small">
                    <el-icon>
                      <Delete />
                    </el-icon>
                  </el-button>
                </template>
              </el-popconfirm>
            </template>
          </el-table-column>
        </el-table>

        <!-- Pagination Footer -->
        <div class="pagination-footer">
          <span class="total-text">Showing {{ pagedRolePermissions.length }} of {{ rolePermissions.length }} mappings</span>
          <el-pagination
            v-model:current-page="rolePermPagination.page"
            v-model:page-size="rolePermPagination.limit"
            :page-sizes="[10, 20, 50]"
            :total="rolePermissions.length"
            :layout="paginationLayout"
            :small="!isDesktop"
            :pager-count="isDesktop ? 7 : 5"
            background
            @size-change="handlePermSizeChange"
            @current-change="handlePermPageChange"
          />
        </div>
      </div>
    </div>

    <!-- ========================================== -->
    <!-- SECTION 2: USER ROLES                     -->
    <!-- ========================================== -->
    <div v-if="activeSection === 'user_roles'" class="section-content">
      <!-- Filter & Action Bar -->
      <div class="glass-panel filter-panel">
        <div class="filter-left">
          <el-select v-model="selectedUserFilter" placeholder="Filter by User" clearable filterable class="user-select"
            @change="fetchUserRoles">
            <el-option v-for="u in usersList" :key="u.id" :label="`${u.username} (${u.full_name || 'No name'})`"
              :value="u.id" />
          </el-select>

          <el-select v-model="selectedUserRoleFilter" placeholder="Filter by Role" clearable class="role-select"
            @change="fetchUserRoles">
            <el-option v-for="role in roles" :key="role.id" :label="role.name" :value="role.id" />
          </el-select>

          <el-button plain @click="fetchUserRoles">
            <el-icon>
              <Refresh />
            </el-icon> Refresh
          </el-button>
        </div>

        <div class="filter-right">
          <el-button type="primary" plain @click="openSyncUserRoleDialog">
            <el-icon>
              <Setting />
            </el-icon> Batch Sync User
          </el-button>
          <el-button type="primary" @click="openAssignUserRoleDialog">
            <el-icon>
              <Plus />
            </el-icon> Assign User Role
          </el-button>
        </div>
      </div>

      <!-- Data Table -->
      <div class="glass-panel table-panel">
        <el-table v-loading="loadingUserRoles" :data="userRoles" style="width: 100%"
          empty-text="No user-role mappings found" class="custom-table">
          <el-table-column v-if="!isMobile" type="index" label="No." width="60" align="center" />
          <el-table-column label="User" min-width="180">
            <template #default="{ row }">
              <div class="user-cell">
                <span class="client-name">{{ getUserDisplay(row.user_id) }}</span>
                <span v-if="getUserSub(row.user_id)" class="meta-sub">{{ getUserSub(row.user_id) }}</span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="Role Name" min-width="160">
            <template #default="{ row }">
              <el-tag effect="dark" type="warning" round class="role-badge">
                {{ getRoleName(row.role_id) }}
              </el-tag>
            </template>
          </el-table-column>

          <el-table-column label="Role Description" min-width="260" show-overflow-tooltip>
            <template #default="{ row }">
              <span class="desc-text">{{ getRoleDesc(row.role_id) }}</span>
            </template>
          </el-table-column>

          <el-table-column label="Assigned At" width="180">
            <template #default="{ row }">
              <span class="date-text">{{ formatDate(row.created_at) }}</span>
            </template>
          </el-table-column>

          <el-table-column label="Action" width="100" align="center" :fixed="isDesktop ? 'right' : false">
            <template #default="{ row }">
              <el-popconfirm title="Remove this role from the user?" confirm-button-text="Remove"
                cancel-button-text="Cancel" confirm-button-type="danger"
                @confirm="deleteUserRole(row.user_id, row.role_id)">
                <template #reference>
                  <el-button type="danger" text size="small">
                    <el-icon>
                      <Delete />
                    </el-icon>
                  </el-button>
                </template>
              </el-popconfirm>
            </template>
          </el-table-column>
        </el-table>
      </div>
    </div>

    <!-- DIALOG: Assign Single Role Permission -->
    <el-dialog v-model="assignRolePermVisible" title="Assign Permission to Role" :width="isMobile ? '92%' : '480px'"
      destroy-on-close class="rbac-modal">
      <el-form :model="assignRolePermForm" label-position="top">
        <el-form-item label="Target Role" required>
          <el-select v-model="assignRolePermForm.role_id" placeholder="Select Role" style="width: 100%">
            <el-option v-for="role in roles" :key="role.id" :label="`${role.name} (#${role.id})`" :value="role.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="Permission" required>
          <el-select v-model="assignRolePermForm.permission_id" placeholder="Select Permission" filterable
            style="width: 100%">
            <el-option v-for="perm in permissions" :key="perm.id"
              :label="`${perm.slug} (${perm.resource} - ${perm.action})`" :value="perm.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="assignRolePermVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" @click="submitAssignRolePerm">
          Assign
        </el-button>
      </template>
    </el-dialog>

    <!-- DIALOG: Batch Sync Role Permissions -->
    <el-dialog v-model="syncRolePermVisible" title="Synchronize Permissions for Role"
      :width="isMobile ? '92%' : '600px'" destroy-on-close class="rbac-modal">
      <el-form :model="syncRolePermForm" label-position="top">
        <el-form-item label="Target Role" required>
          <el-select v-model="syncRolePermForm.role_id" placeholder="Select Role" style="width: 100%"
            @change="onSyncRoleSelected">
            <el-option v-for="role in roles" :key="role.id" :label="`${role.name} (#${role.id})`" :value="role.id" />
          </el-select>
        </el-form-item>

        <el-form-item label="Granted Permissions">
          <div class="checkbox-group-wrapper">
            <el-checkbox-group v-model="syncRolePermForm.permission_ids" class="perm-checkbox-group">
              <el-checkbox v-for="perm in permissions" :key="perm.id" :value="perm.id" class="perm-checkbox-item">
                <div class="perm-checkbox-label">
                  <span class="slug">{{ perm.slug }}</span>
                  <span class="desc">{{ perm.resource }} &bull; {{ perm.action }}</span>
                </div>
              </el-checkbox>
            </el-checkbox-group>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="syncRolePermVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" @click="submitSyncRolePerm">
          Save Permissions
        </el-button>
      </template>
    </el-dialog>

    <!-- DIALOG: Assign Single User Role -->
    <el-dialog v-model="assignUserRoleVisible" title="Assign Role to User" :width="isMobile ? '92%' : '480px'"
      destroy-on-close class="rbac-modal">
      <el-form :model="assignUserRoleForm" label-position="top">
        <el-form-item label="User" required>
          <el-select v-model="assignUserRoleForm.user_id" placeholder="Select User" filterable style="width: 100%">
            <el-option v-for="u in usersList" :key="u.id" :label="`${u.username} (${u.full_name || 'No name'})`"
              :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="Role" required>
          <el-select v-model="assignUserRoleForm.role_id" placeholder="Select Role" style="width: 100%">
            <el-option v-for="role in roles" :key="role.id" :label="role.name" :value="role.id" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="assignUserRoleVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" @click="submitAssignUserRole">
          Assign
        </el-button>
      </template>
    </el-dialog>

    <!-- DIALOG: Batch Sync User Roles -->
    <el-dialog v-model="syncUserRoleVisible" title="Synchronize Roles for User" :width="isMobile ? '92%' : '500px'"
      destroy-on-close class="rbac-modal">
      <el-form :model="syncUserRoleForm" label-position="top">
        <el-form-item label="Target User" required>
          <el-select v-model="syncUserRoleForm.user_id" placeholder="Select User" filterable style="width: 100%"
            @change="onSyncUserChanged">
            <el-option v-for="u in usersList" :key="u.id" :label="`${u.username} (${u.full_name || 'No name'})`"
              :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="Assigned Roles">
          <div class="checkbox-group-wrapper">
            <el-checkbox-group v-model="syncUserRoleForm.role_ids" class="role-checkbox-group">
              <el-checkbox v-for="role in roles" :key="role.id" :value="role.id" class="role-checkbox-item">
                <div class="perm-checkbox-label">
                  <span class="slug">{{ role.name }}</span>
                  <span class="desc">{{ role.description }}</span>
                </div>
              </el-checkbox>
            </el-checkbox-group>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="syncUserRoleVisible = false">Cancel</el-button>
        <el-button type="primary" :loading="submitting" @click="submitSyncUserRole">
          Save Roles
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, watch, onMounted, onUnmounted } from 'vue'
import axios from 'axios'
import { ElMessage } from 'element-plus'
import {
  Key,
  Refresh,
  Plus,
  Delete,
  Setting,
  User,
  Management,
} from '@element-plus/icons-vue'
import UserManagement from '@/components/UserManagement.vue'
import RoleManagement from '@/components/RoleManagement.vue'
import { rbacService } from '@/services/rbac.service'
import { userService } from '@/services/user.service'
import { useResponsive } from '@/composables/useResponsive'
import { usePermissions } from '@/composables/usePermissions'
import { useQuerySync } from '@/composables/useQuerySync'
import type { Role, Permission, RolePermission, UserRole, UserItem } from '@/types/rbac'

const { isMobile, isDesktop } = useResponsive()
const { canAccessUserManagement } = usePermissions()
const { route, syncQuery, getQueryString, getQueryNumber } = useQuerySync()

const validSections = ['users', 'roles', 'role_permissions', 'user_roles'] as const
type RbacSection = typeof validSections[number]

const initialSection = getQueryString('section', '') as RbacSection
const activeSection = ref<RbacSection>(
  validSections.includes(initialSection)
    ? (initialSection === 'users' && !canAccessUserManagement.value ? 'roles' : initialSection)
    : (canAccessUserManagement.value ? 'users' : 'roles')
)

const onRolesChanged = async () => {
  await fetchLookups()
}

// Lookup lists
const roles = ref<Role[]>([])
const permissions = ref<Permission[]>([])
const usersList = ref<UserItem[]>([])

// Role Permissions state
const rolePermissions = ref<RolePermission[]>([])
const loadingRolePerms = ref(false)
const selectedRoleFilter = ref<number | undefined>(getQueryNumber('role_id'))

const rolePermPagination = reactive({
  page: getQueryNumber('perm_page', 1) || 1,
  limit: getQueryNumber('perm_limit', 10) || 10,
})

const pagedRolePermissions = computed(() => {
  const start = (rolePermPagination.page - 1) * rolePermPagination.limit
  return rolePermissions.value.slice(start, start + rolePermPagination.limit)
})

const syncUrl = () => {
  syncQuery(
    {
      section: activeSection.value,
      role_id: selectedRoleFilter.value,
      perm_page: activeSection.value === 'role_permissions' ? rolePermPagination.page : undefined,
      perm_limit: activeSection.value === 'role_permissions' ? rolePermPagination.limit : undefined,
    },
    {
      section: canAccessUserManagement.value ? 'users' : 'roles',
      perm_page: 1,
      perm_limit: 10,
    }
  )
}

watch(activeSection, () => {
  syncUrl()
})

const handleRoleFilterChange = () => {
  rolePermPagination.page = 1
  syncUrl()
  fetchRolePermissions()
}

const paginationLayout = computed(() => {
  const isSingle = rolePermissions.value.length <= rolePermPagination.limit
  if (isSingle) {
    return isMobile.value ? '' : 'sizes'
  }
  return isMobile.value ? 'prev, pager, next' : (isDesktop.value ? 'sizes, prev, pager, next, jumper' : 'sizes, prev, pager, next')
})

const handlePermPageChange = (newPage: number) => {
  rolePermPagination.page = newPage
  syncUrl()
}

const handlePermSizeChange = (newLimit: number) => {
  rolePermPagination.limit = newLimit
  rolePermPagination.page = 1
  syncUrl()
}

watch(
  () => [route.query.section, route.query.role_id, route.query.perm_page, route.query.perm_limit],
  () => {
    const s = getQueryString('section') as RbacSection
    if (s && validSections.includes(s) && activeSection.value !== s) {
      activeSection.value = s
    }
    const rId = getQueryNumber('role_id')
    if (selectedRoleFilter.value !== rId) {
      selectedRoleFilter.value = rId
      fetchRolePermissions()
    }
    const pp = getQueryNumber('perm_page', 1) || 1
    const pl = getQueryNumber('perm_limit', 10) || 10
    if (rolePermPagination.page !== pp || rolePermPagination.limit !== pl) {
      rolePermPagination.page = pp
      rolePermPagination.limit = pl
    }
  }
)

// User Roles state
const userRoles = ref<UserRole[]>([])
const loadingUserRoles = ref(false)
const selectedUserFilter = ref<number | undefined>(undefined)
const selectedUserRoleFilter = ref<number | undefined>(undefined)

// Modal states
const submitting = ref(false)
const assignRolePermVisible = ref(false)
const assignRolePermForm = reactive({ role_id: undefined as number | undefined, permission_id: undefined as number | undefined })

const syncRolePermVisible = ref(false)
const syncRolePermForm = reactive({ role_id: undefined as number | undefined, permission_ids: [] as number[] })

const assignUserRoleVisible = ref(false)
const assignUserRoleForm = reactive({ user_id: undefined as number | undefined, role_id: undefined as number | undefined })

const syncUserRoleVisible = ref(false)
const syncUserRoleForm = reactive({ user_id: undefined as number | undefined, role_ids: [] as number[] })

// Lookup helpers
const getRoleName = (id: number) => roles.value.find((r) => r.id === id)?.name || '-'
const getRoleDesc = (id: number) => roles.value.find((r) => r.id === id)?.description || '-'
const getPermSlug = (id: number) => permissions.value.find((p) => p.id === id)?.slug || '-'
const getPermResource = (id: number) => permissions.value.find((p) => p.id === id)?.resource || '-'
const getPermAction = (id: number) => permissions.value.find((p) => p.id === id)?.action || '-'
const getUserDisplay = (id: number) => {
  const user = usersList.value.find((u) => u.id === id)
  if (!user) return '-'
  return user.full_name ? `${user.username} (${user.full_name})` : user.username
}
const getUserSub = (id: number) => {
  const user = usersList.value.find((u) => u.id === id)
  if (!user) return ''
  return user.full_name ? `@${user.username}` : (user.role || '')
}

const formatDate = (isoStr: string) => {
  if (!isoStr) return '-'
  try {
    return new Date(isoStr).toLocaleString()
  } catch {
    return isoStr
  }
}

// Fetch lookups
let lookupsAbortController: AbortController | null = null
let rolePermsAbortController: AbortController | null = null
let userRolesAbortController: AbortController | null = null

const fetchLookups = async () => {
  if (lookupsAbortController) {
    lookupsAbortController.abort()
  }
  lookupsAbortController = new AbortController()
  const controller = lookupsAbortController
  try {
    const [rolesRes, permsRes, usersRes] = await Promise.all([
      rbacService.listRoles(controller.signal),
      rbacService.listPermissions(controller.signal),
      userService.list(1, 1000, undefined, undefined, controller.signal),
    ])
    if (rolesRes.data) roles.value = rolesRes.data
    if (permsRes.data) permissions.value = permsRes.data
    if (usersRes.data?.items) usersList.value = usersRes.data.items
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    ElMessage.error('Failed to fetch roles, permissions & users lookup')
  }
}

const getErrorMessage = (err: unknown, fallback: string): string => {
  if (err && typeof err === 'object' && 'response' in err) {
    const res = (err as { response?: { data?: { message?: string } } }).response
    if (res?.data?.message) return res.data.message
  }
  if (err instanceof Error) return err.message
  return fallback
}

// Fetch Role Permissions
const fetchRolePermissions = async () => {
  if (rolePermsAbortController) {
    rolePermsAbortController.abort()
  }
  rolePermsAbortController = new AbortController()
  const controller = rolePermsAbortController
  loadingRolePerms.value = true
  try {
    const res = await rbacService.listRolePermissions(selectedRoleFilter.value, undefined, controller.signal)
    rolePermissions.value = res.data || []
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    ElMessage.error(getErrorMessage(err, 'Failed to fetch role permissions'))
  } finally {
    if (rolePermsAbortController === controller) {
      loadingRolePerms.value = false
    }
  }
}

// Fetch User Roles
const fetchUserRoles = async () => {
  if (userRolesAbortController) {
    userRolesAbortController.abort()
  }
  userRolesAbortController = new AbortController()
  const controller = userRolesAbortController
  loadingUserRoles.value = true
  try {
    const res = await rbacService.listUserRoles(selectedUserFilter.value, selectedUserRoleFilter.value, controller.signal)
    userRoles.value = res.data || []
  } catch (err: unknown) {
    if (axios.isCancel(err) || (err instanceof Error && (err.name === 'CanceledError' || err.name === 'AbortError'))) return
    ElMessage.error(getErrorMessage(err, 'Failed to fetch user roles'))
  } finally {
    if (userRolesAbortController === controller) {
      loadingUserRoles.value = false
    }
  }
}

// Action Handlers: Role Permissions
const openAssignRolePermDialog = () => {
  assignRolePermForm.role_id = selectedRoleFilter.value || roles.value[0]?.id
  assignRolePermForm.permission_id = undefined
  assignRolePermVisible.value = true
}

const submitAssignRolePerm = async () => {
  if (!assignRolePermForm.role_id || !assignRolePermForm.permission_id) {
    ElMessage.warning('Please select both Role and Permission')
    return
  }
  submitting.value = true
  try {
    await rbacService.assignRolePermission({
      role_id: assignRolePermForm.role_id,
      permission_id: assignRolePermForm.permission_id,
    })
    ElMessage.success('Permission assigned successfully')
    assignRolePermVisible.value = false
    await fetchRolePermissions()
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to assign permission'))
  } finally {
    submitting.value = false
  }
}

const openSyncRolePermDialog = () => {
  syncRolePermForm.role_id = selectedRoleFilter.value || roles.value[0]?.id
  onSyncRoleSelected(syncRolePermForm.role_id)
  syncRolePermVisible.value = true
}

const onSyncRoleSelected = (roleId?: number) => {
  if (!roleId) {
    syncRolePermForm.permission_ids = []
    return
  }
  // Populate existing assigned permission IDs
  syncRolePermForm.permission_ids = rolePermissions.value
    .filter((rp) => rp.role_id === roleId)
    .map((rp) => rp.permission_id)
}

const submitSyncRolePerm = async () => {
  if (!syncRolePermForm.role_id) {
    ElMessage.warning('Please select a Role')
    return
  }
  submitting.value = true
  try {
    await rbacService.syncRolePermissions({
      role_id: syncRolePermForm.role_id,
      permission_ids: syncRolePermForm.permission_ids,
    })
    ElMessage.success('Role permissions synchronized successfully')
    syncRolePermVisible.value = false
    await fetchRolePermissions()
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to sync role permissions'))
  } finally {
    submitting.value = false
  }
}

const deleteRolePermission = async (roleId: number, permId: number) => {
  try {
    await rbacService.deleteRolePermission(roleId, permId)
    ElMessage.success('Permission revoked from role')
    await fetchRolePermissions()
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to revoke permission'))
  }
}

// Action Handlers: User Roles
const openAssignUserRoleDialog = () => {
  assignUserRoleForm.user_id = selectedUserFilter.value || usersList.value[0]?.id
  assignUserRoleForm.role_id = roles.value[0]?.id
  assignUserRoleVisible.value = true
}

const submitAssignUserRole = async () => {
  if (!assignUserRoleForm.user_id || !assignUserRoleForm.role_id) {
    ElMessage.warning('Please select a User and a Role')
    return
  }
  submitting.value = true
  try {
    await rbacService.assignUserRole({
      user_id: assignUserRoleForm.user_id,
      role_id: assignUserRoleForm.role_id,
    })
    ElMessage.success('Role assigned to user successfully')
    assignUserRoleVisible.value = false
    await fetchUserRoles()
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to assign role to user'))
  } finally {
    submitting.value = false
  }
}

const openSyncUserRoleDialog = () => {
  syncUserRoleForm.user_id = selectedUserFilter.value || usersList.value[0]?.id
  if (syncUserRoleForm.user_id) {
    onSyncUserChanged(syncUserRoleForm.user_id)
  } else {
    syncUserRoleForm.role_ids = []
  }
  syncUserRoleVisible.value = true
}

const onSyncUserChanged = (userId?: number) => {
  if (!userId) {
    syncUserRoleForm.role_ids = []
    return
  }
  syncUserRoleForm.role_ids = userRoles.value
    .filter((ur) => ur.user_id === userId)
    .map((ur) => ur.role_id)
}

const submitSyncUserRole = async () => {
  if (!syncUserRoleForm.user_id) {
    ElMessage.warning('Please select a User')
    return
  }
  submitting.value = true
  try {
    await rbacService.syncUserRoles({
      user_id: syncUserRoleForm.user_id,
      role_ids: syncUserRoleForm.role_ids,
    })
    ElMessage.success('User roles synchronized successfully')
    syncUserRoleVisible.value = false
    await fetchUserRoles()
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to sync user roles'))
  } finally {
    submitting.value = false
  }
}

const deleteUserRole = async (userId: number, roleId: number) => {
  try {
    await rbacService.deleteUserRole(userId, roleId)
    ElMessage.success('Role removed from user')
    await fetchUserRoles()
  } catch (err: unknown) {
    ElMessage.error(getErrorMessage(err, 'Failed to remove role from user'))
  }
}

onMounted(async () => {
  await fetchLookups()
  await Promise.all([fetchRolePermissions(), fetchUserRoles()])
})

onUnmounted(() => {
  if (lookupsAbortController) lookupsAbortController.abort()
  if (rolePermsAbortController) rolePermsAbortController.abort()
  if (userRolesAbortController) userRolesAbortController.abort()
})
</script>

<style scoped>
.rbac-management {
  display: flex;
  flex-direction: column;
  gap: 1.25rem;
}

.rbac-header-tabs {
  padding: 0.75rem 1.25rem;
  border-radius: 12px;
  display: flex;
  align-items: center;
}

.section-switch {
  display: flex;
}

.section-switch :deep(.el-radio-button__inner) {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  font-weight: 600;
  padding: 0.6rem 1.5rem;
}

.section-content {
  display: flex;
  flex-direction: column;
  gap: 1rem;
}

.filter-panel {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 1rem;
  padding: 1rem 1.5rem;
  border-radius: 12px;
}

.filter-left,
.filter-right {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  flex-wrap: wrap;
}

.role-select {
  width: 200px;
}

.user-input {
  width: 180px;
}

.table-panel {
  border-radius: 12px;
  overflow: hidden;
  padding: 0.5rem;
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

.role-badge {
  font-weight: 600;
  letter-spacing: 0.02em;
}

.mono-slug {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-weight: 600;
  font-size: 0.88rem;
  color: var(--el-color-primary);
}

.id-badge {
  font-family: ui-monospace, monospace;
  font-weight: 700;
  color: var(--el-text-color-secondary);
}

.desc-text {
  color: var(--el-text-color-regular);
  font-size: 0.88rem;
}

.date-text {
  color: var(--el-text-color-secondary);
  font-size: 0.82rem;
}

.checkbox-group-wrapper {
  max-height: 280px;
  overflow-y: auto;
  padding: 0.5rem;
  border: 1px solid var(--border-color);
  border-radius: 8px;
  background: var(--bg-box);
  width: 100%;
}

.perm-checkbox-group,
.role-checkbox-group {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.perm-checkbox-item,
.role-checkbox-item {
  margin-right: 0 !important;
  display: flex;
  align-items: flex-start;
  padding: 0.35rem 0.5rem;
  border-radius: 6px;
  transition: background 0.2s ease;
}

.perm-checkbox-item:hover,
.role-checkbox-item:hover {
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

:deep(.rbac-modal .el-dialog__body) {
  padding-top: 1rem;
}

/* Responsive Media Queries utilizing Tailwind Breakpoint sizes */
/* Tailwind md: 768px (Mobile < 768px) */
@media (max-width: 767px) {
  .rbac-header-tabs {
    padding: 8px;
    overflow-x: auto;
  }

  .section-switch {
    width: 100%;
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .section-switch :deep(.el-radio-button) {
    flex: 1 1 auto;
  }

  .section-switch :deep(.el-radio-button__inner) {
    width: 100%;
    justify-content: center;
    padding: 8px 10px;
    font-size: 12px;
  }

  .filter-panel {
    flex-direction: column;
    align-items: stretch;
    padding: 14px;
    gap: 12px;
  }

  .filter-left,
  .filter-right {
    flex-direction: column;
    align-items: stretch;
    width: 100%;
    gap: 10px;
  }

  .role-select,
  .user-select {
    width: 100% !important;
  }

  .filter-left .el-button,
  .filter-right .el-button {
    width: 100%;
  }

  .table-panel {
    padding: 8px;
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
