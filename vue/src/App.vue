<template>
  <router-view />
</template>

<script setup lang="ts">
import { useOfflineNotification } from '@/composables/useOfflineNotification'

// Initialize app-wide offline & connectivity notification
useOfflineNotification()
</script>

<style>
/* Global App layout styles */
#app {
  min-height: 100vh;
  width: 100%;
}
</style>
