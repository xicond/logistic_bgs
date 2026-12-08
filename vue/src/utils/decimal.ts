import Decimal from 'decimal.js-light'

/**
 * Multiplies two numbers in base-10 decimal arithmetic and rounds half-up
 * to the specified decimal places, avoiding IEEE-754 scaling errors.
 */
export function mulRound(a: number, b: number, dp: number): number {
  return new Decimal(a || 0)
    .times(b || 0)
    .toDecimalPlaces(dp, Decimal.ROUND_HALF_UP)
    .toNumber()
}

/**
 * Multiplies two numbers in base-10 decimal arithmetic and applies ceiling
 * to the specified decimal places.
 */
export function mulCeil(a: number, b: number, dp = 0): number {
  return new Decimal(a || 0)
    .times(b || 0)
    .toDecimalPlaces(dp, Decimal.ROUND_CEIL)
    .toNumber()
}

/**
 * Sums numbers in base-10 decimal arithmetic and rounds half-up to dp places.
 */
export function addRound(dp: number, ...vals: number[]): number {
  let sum = new Decimal(0)
  for (const v of vals) {
    sum = sum.plus(v || 0)
  }
  return sum.toDecimalPlaces(dp, Decimal.ROUND_HALF_UP).toNumber()
}
