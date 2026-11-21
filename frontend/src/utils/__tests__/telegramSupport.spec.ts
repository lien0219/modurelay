import { describe, expect, it } from 'vitest'

import { buildTelegramSupportUrl } from '../telegramSupport'

describe('buildTelegramSupportUrl', () => {
  it('normalizes the optional @ prefix and builds a fixed Telegram origin', () => {
    expect(buildTelegramSupportUrl('  @King_kkmomo  ')).toBe('https://t.me/King_kkmomo')
  })

  it.each(['', '@', 'ab', 'support/name', 'support?start=unsafe', '@@support', 'support.test'])('rejects invalid usernames: %s', username => {
    expect(buildTelegramSupportUrl(username)).toBe('')
  })

  it('accepts Telegram usernames from five to 32 ASCII letters, digits, and underscores', () => {
    expect(buildTelegramSupportUrl('12345')).toBe('https://t.me/12345')
    expect(buildTelegramSupportUrl('_support')).toBe('https://t.me/_support')
    expect(buildTelegramSupportUrl('a' + 'b'.repeat(31))).toBe('https://t.me/' + 'a' + 'b'.repeat(31))
    expect(buildTelegramSupportUrl('a' + 'b'.repeat(32))).toBe('')
  })
})
