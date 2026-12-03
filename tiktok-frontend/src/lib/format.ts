export function formatCount(n: number): string {
  if (n < 1000) return String(n)
  if (n < 10000) return `${(n / 1000).toFixed(1)}k`
  if (n < 100000000) return `${Math.round(n / 10000)}w`
  return `${(n / 100000000).toFixed(1)}亿`
}
