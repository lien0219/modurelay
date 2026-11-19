const TELEGRAM_USERNAME_PATTERN = /^[A-Za-z0-9_]{5,32}$/

export function normalizeTelegramSupportUsername(value: unknown): string {
  if (typeof value !== 'string') return ''
  const username = value.trim().replace(/^@/, '')
  return TELEGRAM_USERNAME_PATTERN.test(username) ? username : ''
}

export function buildTelegramSupportUrl(value: unknown): string {
  const username = normalizeTelegramSupportUsername(value)
  return username ? 'https://t.me/' + username : ''
}
