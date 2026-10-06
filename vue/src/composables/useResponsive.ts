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
  const isTablet = breakpoints.between('md', 'lg') // 768px - 1023px
  const isDesktop = breakpoints.greaterOrEqual('lg') // >= 1024px
  const isWide = breakpoints.greaterOrEqual('xl') // >= 1280px

  return {
    breakpoints,
    isMobile,
    isSmallMobile,
    isTablet,
    isDesktop,
    isWide,
    // Direct boolean refs for Tailwind breakpoints
    sm: breakpoints.sm,
    md: breakpoints.md,
    lg: breakpoints.lg,
    xl: breakpoints.xl,
    xxl: breakpoints['2xl'],
  }
}
