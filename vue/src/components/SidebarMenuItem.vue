<script setup lang="ts">
import { computed, type Component } from 'vue'
import type { RouteLocationRaw } from 'vue-router'

interface Props {
  index: string
  to?: RouteLocationRaw
  route?: RouteLocationRaw
  title?: string
  icon?: Component | object | string
  disabled?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  to: undefined,
  route: undefined,
  title: '',
  icon: undefined,
  disabled: false,
})

const cleanIndex = computed(() => {
  const idx = props.index || ''
  return idx.startsWith('/') ? idx.slice(1) || 'dashboard' : idx
})

const resolvedTo = computed<RouteLocationRaw>(() => {
  if (props.to) return props.to
  const idx = props.index || ''
  if (idx.startsWith('/')) return idx
  return idx === 'dashboard' ? '/dashboard' : `/${idx}`
})

const resolvedRoute = computed(() => props.route || resolvedTo.value)

function handleLinkClick(event: MouseEvent) {
  // Let the browser open a new tab natively on Cmd/Ctrl/Shift/Alt/middle-click
  // without letting the click bubble up to Element Plus <el-menu router>.
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
    event.stopPropagation()
  }
}
</script>

<template>
  <el-menu-item
    :index="cleanIndex"
    :route="resolvedRoute"
    :disabled="disabled"
    v-bind="$attrs"
  >
    <router-link
      :to="resolvedTo"
      class="clean-link sidebar-item-icon-link"
      tabindex="-1"
      aria-hidden="true"
      @click="handleLinkClick"
      @auxclick="handleLinkClick"
    >
      <el-icon v-if="icon || $slots.icon">
        <component :is="icon" v-if="icon" />
        <slot name="icon" v-else />
      </el-icon>
    </router-link>
    <template #title>
      <router-link
        :to="resolvedTo"
        class="clean-link sidebar-item-text-link"
        @click="handleLinkClick"
        @auxclick="handleLinkClick"
      >
        <span><slot>{{ title }}</slot></span>
      </router-link>
    </template>
  </el-menu-item>
</template>

<style scoped>
.clean-link {
  color: inherit;
  text-decoration: none;
  outline: none;
}

.clean-link:hover,
.clean-link:focus,
.clean-link:active,
.clean-link:visited {
  color: inherit;
  text-decoration: none;
}

.sidebar-item-icon-link {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: inherit;
}

.sidebar-item-text-link {
  display: inline-flex;
  align-items: center;
  flex: 1;
  width: 100%;
  height: 100%;
  color: inherit;
}
</style>

