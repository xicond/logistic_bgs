import { computed } from 'vue'
import { useBreakpoints, breakpointsTailwind } from '@vueuse/core'

/**
 * Responsive composable utilizing @vueuse/core and standard Tailwind CSS breakpoints:
 * - sm: 640px
 * - md: 768px
 * - lg: 1024px
 * - xl: 1280px
 * - 2xl: 1536px
 */
export function useResponsive() {
  const breakpoints = useBreakpoints(breakpointsTailwind)

  // Standard responsive states
  const isMobile = breakpoints.smaller('md') // < 768px
  const isSmallMobile = breakpoints.smaller('sm') // < 640px
  const isTablet = breakpoints.between('md', 'lg') // 768px - 1024px
  const isTabletOrMobile = breakpoints.smallerOrEqual('lg') // <= 1024px
  const isDesktop = breakpoints.greater('lg') // > 1024px
  const isWide = breakpoints.greaterOrEqual('xl') // >= 1280px

  // Adaptive pagination layout:
  // - Mobile (< 768px): compact navigation
  // - Tablet (768px - 1024px): compact total and page numbers
  // - Desktop (> 1024px): full controls with sizes and jumper
  const paginationLayout = computed(() => {
    if (isMobile.value) return 'prev, pager, next'
    if (isTabletOrMobile.value) return 'total, prev, pager, next'
    return 'total, sizes, prev, pager, next, jumper'
  })

  return {
    breakpoints,
    isMobile,
    isSmallMobile,
    isTablet,
    isTabletOrMobile,
    isDesktop,
    isWide,
    paginationLayout,
    // Direct boolean refs for Tailwind breakpoints
    sm: breakpoints.sm,
    md: breakpoints.md,
    lg: breakpoints.lg,
    xl: breakpoints.xl,
    xxl: breakpoints['2xl'],
  }
}
