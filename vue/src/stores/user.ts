import { defineStore } from 'pinia'
import { computed } from 'vue'
import { useAuthStore } from './auth'

export const useUserStore = defineStore('user', () => {
  const authStore = useAuthStore()

  const user = computed(() => authStore.user)
  const permissions = computed<string[]>(() => authStore.permissions)
  const roles = computed<string[]>(() => authStore.user?.roles || [])

  return {
    user,
    permissions,
    roles,
  }
})
