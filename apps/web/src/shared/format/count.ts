const number = new Intl.NumberFormat('uk-UA', { maximumFractionDigits: 0 })

/** 15020 → "15 020" with non-breaking spaces, so a number never wraps. */
export function formatCount(n: number): string {
  return number.format(n).replace(/\s/g, '\u00a0')
}
