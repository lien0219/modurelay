export function usd(value: string) {
  return value.startsWith('-') ? `-$${value.slice(1)}` : `$${value}`
}

// Display arithmetic only. The server independently calculates every preview and receipt.
function money(units: bigint) {
  const digits = (units < 0 ? -units : units).toString().padStart(9, '0')
  return `${units < 0 ? '-' : ''}$${digits.slice(0, -8)}.${digits.slice(-8)}`
}
export function amount(rows: { amount_usd: string }[], opening?: string) {
  let units = BigInt(0)
  for (const row of rows) {
    if (!/^\d+\.\d{8}$/.test(row.amount_usd)) return '—'
    units += BigInt(row.amount_usd.replace('.', ''))
  }
  if (opening == null) return money(units)
  if (!/^-?\d+\.\d{8}$/.test(opening)) return '—'
  const before = BigInt(opening.replace('.', ''))
  return `${money(before)} → ${money(before + units)}`
}
