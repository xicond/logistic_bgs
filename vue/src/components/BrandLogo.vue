<template>
  <div class="brand-logo" :style="{ width: `${size}px`, height: `${size}px` }">
    <svg viewBox="0 0 120 120" fill="none" xmlns="http://www.w3.org/2000/svg" class="logo-svg">
      <defs>
        <linearGradient :id="`bgs-grad-${uid}`" x1="10%" y1="10%" x2="90%" y2="90%">
          <stop offset="0%" stop-color="#6366F1" />
          <stop offset="50%" stop-color="#3B82F6" />
          <stop offset="100%" stop-color="#06B6D4" />
        </linearGradient>
        <linearGradient :id="`bgs-accent-${uid}`" x1="0%" y1="100%" x2="100%" y2="0%">
          <stop offset="0%" stop-color="#06B6D4" stop-opacity="0.8" />
          <stop offset="100%" stop-color="#A855F7" stop-opacity="0.9" />
        </linearGradient>
        <radialGradient :id="`bgs-glow-${uid}`" cx="50%" cy="50%" r="50%">
          <stop offset="0%" stop-color="#3B82F6" stop-opacity="0.25" />
          <stop offset="100%" stop-color="#0F172A" stop-opacity="0" />
        </radialGradient>
      </defs>

      <!-- Ambient Glow -->
      <circle cx="60" cy="60" r="54" :fill="`url(#bgs-glow-${uid})`" />

      <!-- Outer Protective Shield / Hexagon -->
      <polygon
        points="60,8 106,34 106,86 60,112 14,86 14,34"
        :stroke="`url(#bgs-grad-${uid})`"
        stroke-width="5"
        stroke-linejoin="round"
        fill="#0F172A"
        fill-opacity="0.85"
      />

      <!-- Dynamic Airfreight Speed Wing -->
      <path d="M32 64 L54 36 L78 36 L48 74 L32 64 Z" :fill="`url(#bgs-accent-${uid})`" />

      <!-- Forward Momentum Arrow -->
      <path d="M48 36 L88 36 L72 84 L56 84 L68 52 L38 52 Z" :fill="`url(#bgs-grad-${uid})`" />

      <!-- Speed Dash lines -->
      <rect x="22" y="44" width="8" height="3.5" rx="1.75" fill="#06B6D4" opacity="0.8" />
      <rect x="18" y="52" width="14" height="3.5" rx="1.75" fill="#38BDF8" opacity="0.9" />
      <rect x="24" y="60" width="6" height="3.5" rx="1.75" fill="#6366F1" opacity="0.8" />

      <!-- Core Security Spark -->
      <circle cx="60" cy="60" r="3.5" fill="#FFFFFF" />
      <circle cx="60" cy="60" r="6" stroke="#38BDF8" stroke-width="1.5" stroke-opacity="0.8" />
    </svg>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    size?: number
  }>(),
  {
    size: 32,
  }
)

const uid = computed(() => Math.random().toString(36).substring(2, 8))
</script>

<style scoped>
.brand-logo {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  transition: transform 0.3s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.brand-logo:hover {
  transform: scale(1.08) rotate(2deg);
}

.logo-svg {
  width: 100%;
  height: 100%;
  display: block;
  filter: drop-shadow(0 4px 12px rgba(99, 102, 241, 0.35));
}
</style>

