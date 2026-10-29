import { computed } from 'vue'
import { useUserStore } from '@/stores/user'

/**
 * Checks if a pattern matches a target permission slug supporting hierarchical wildcards.
 * - '*' matches everything.
 * - 'quotation:*' matches 'quotation:read', 'quotation:write', 'quotation:delete', etc.
 * - 'report:daily:*' matches 'report:daily:export', etc.
 * - Exact match matches target.
 */
export function matchPermission(pattern: string, target: string): boolean {
  if (pattern === '*' || pattern === target) return true
  if (pattern.endsWith(':*')) {
    const prefix = pattern.slice(0, -1) // keeps the colon, e.g. "quotation:"
    if (target.startsWith(prefix)) return true
    return false
  }

  // Action mode dependencies:
  // if can :generate, can :write (and can :read)
  // if can :import, can :write (and can :read)
  // if can :write, can :read
  const pLastIdx = pattern.lastIndexOf(':')
  const tLastIdx = target.lastIndexOf(':')
  if (pLastIdx !== -1 && tLastIdx !== -1) {
    const pRes = pattern.slice(0, pLastIdx)
    const pAct = pattern.slice(pLastIdx + 1)
    const tRes = target.slice(0, tLastIdx)
    const tAct = target.slice(tLastIdx + 1)

    const resMatch =
      pRes === tRes

    if (resMatch) {
      if (pAct === 'generate' && (tAct === 'write' || tAct === 'read')) {
        return true
      }
      if (pAct === 'import' && (tAct === 'write' || tAct === 'read')) {
        return true
      }
      if (pAct === 'write' && tAct === 'read') {
        return true
      }
    }
  }

  return false
}

export function usePermissions() {
  const userStore = useUserStore()

  const permissions = computed<string[]>(() => userStore.permissions)
  const roles = computed<string[]>(() => userStore.roles)
  const menus = computed<string[]>(() => userStore.menus)
  const isAdmin = computed<boolean>(() => {
    return (
      userStore.user?.role?.toLowerCase() === 'admin' ||
      userStore.roles.some((r) => r.toLowerCase() === 'admin')
    )
  })

  /**
   * Check if user has a specific permission slug, considering hierarchical wildcards (*, quotation:*, etc.) or admin role.
   */
  const hasPermission = (permissionSlug: string): boolean => {
    if (isAdmin.value) return true
    const list = userStore.permissions
    return list.some((p) => matchPermission(p, permissionSlug))
  }

  /**
   * Check if user has any of the provided permission slugs.
   */
  const hasAnyPermission = (slugs: string[]): boolean => {
    if (isAdmin.value) return true
    return slugs.some((slug) => hasPermission(slug))
  }

  /**
   * Check if user has all of the provided permission slugs.
   */
  const hasAllPermissions = (slugs: string[]): boolean => {
    if (isAdmin.value) return true
    return slugs.every((slug) => hasPermission(slug))
  }

  /**
   * Rule: read can read all, (List)
   * User can read/view a resource if they have read or any action on it (write/create/update/delete).
   */
  const canRead = (resource: string): boolean => {
    if (isAdmin.value) return true
    return hasAnyPermission([
      `${resource}:read`,
      `${resource}:write`,
      `${resource}:create`,
      `${resource}:update`,
      `${resource}:delete`,
      resource,
    ])
  }

  /**
   * Rule: write can create, and update (action)
   * Rule: create can create (action)
   */
  const canCreate = (resource: string): boolean => {
    if (isAdmin.value) return true
    return hasAnyPermission([
      `${resource}:create`,
      `${resource}:write`,
    ])
  }

  /**
   * Rule: write can create, and update (action)
   * Rule: update can update all, (action)
   */
  const canUpdate = (resource: string): boolean => {
    if (isAdmin.value) return true
    return hasAnyPermission([
      `${resource}:update`,
      `${resource}:write`,
    ])
  }

  /**
   * Rule: delete can delete all (action)
   */
  const canDelete = (resource: string): boolean => {
    if (isAdmin.value) return true
    return hasPermission(`${resource}:delete`)
  }

  /**
   * Menu access mappings:
   * Master User Management => user_login
   * Master Client => client
   * Master RBAC => user_login:write
   * Master Activity => activity
   * Master Quotations => quotation
   */
  const canAccessUserManagement = computed<boolean>(() => menus.value.includes('users') || canRead('user_login'))
  const canAccessClient = computed<boolean>(() => menus.value.includes('clients') || canRead('client') || hasPermission('client:*'))
  const canAccessRbac = computed<boolean>(() => menus.value.includes('rbac') || hasPermission('user_login:write'))
  const canAccessActivity = computed<boolean>(() => menus.value.includes('activities') || canRead('activity'))
  const canAccessQuotation = computed<boolean>(() => menus.value.includes('quotations') || canRead('quotation'))
  const canImportQuotation = computed<boolean>(() => {
    if (isAdmin.value) return true
    return hasPermission('quotation:import') || hasPermission('quotation:*')
  })
  const canAccessProforma = computed<boolean>(() => menus.value.includes('proforma') || canRead('proforma') || canRead('activity') || canRead('quotation'))
  const canAccessInvoice = computed<boolean>(() => menus.value.includes('invoices') || canRead('invoice'))
  const canWriteInvoice = computed<boolean>(() => {
    if (isAdmin.value) return true
    return hasPermission('invoice:write')
  })
  const canDeleteInvoice = computed<boolean>(() => {
    if (isAdmin.value) return true
    return hasPermission('invoice:delete')
  })
  const canReadInvoice = computed<boolean>(() => {
    if (isAdmin.value) return true
    return hasPermission('invoice:read')
  })
  const canAccessAdmin = computed<boolean>(() => {
    return (
      canAccessUserManagement.value ||
      canAccessRbac.value
    )
  })
  const canAccessMaster = computed<boolean>(() => {
    return (
      canAccessClient.value ||
      canAccessQuotation.value
    )
  })
  const canAccessTransactions = computed<boolean>(() => {
    return (
      canAccessActivity.value ||
      canAccessProforma.value ||
      canAccessInvoice.value
    )
  })

  return {
    permissions,
    roles,
    menus,
    isAdmin,
    hasPermission,
    hasAnyPermission,
    hasAllPermissions,
    canRead,
    canCreate,
    canUpdate,
    canDelete,
    canImportQuotation,
    canAccessUserManagement,
    canAccessClient,
    canAccessRbac,
    canAccessActivity,
    canAccessQuotation,
    canAccessProforma,
    canAccessInvoice,
    canWriteInvoice,
    canDeleteInvoice,
    canReadInvoice,
    canAccessAdmin,
    canAccessMaster,
    canAccessTransactions,
    matchPermission,
  }
}
