import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

import { afterEach, describe, expect, it, vi } from 'vitest'

const directory = dirname(fileURLToPath(import.meta.url))
const appLayoutSource = readFileSync(resolve(directory, '../AppLayout.vue'), 'utf8')
const consoleShellSource = readFileSync(resolve(directory, '../../../styles/console-shell.css'), 'utf8')
const consoleAdminPagesSource = readFileSync(resolve(directory, '../../../styles/console-admin-pages.css'), 'utf8')
const settingsViewSource = readFileSync(resolve(directory, '../../../views/admin/SettingsView.vue'), 'utf8')
const channelStatusSource = readFileSync(resolve(directory, '../../../views/user/ChannelStatusV2View.vue'), 'utf8')
const emailVerificationSource = readFileSync(resolve(directory, '../../../views/user/EmailVerificationView.vue'), 'utf8')
const smsVerificationSource = readFileSync(resolve(directory, '../../../views/user/SMSVerificationView.vue'), 'utf8')

describe('shared sticky header offset', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('tracks the rendered header height on the page layout container', () => {
    expect(appLayoutSource).toContain('observeHeaderHeight')
    expect(appLayoutSource).toContain("querySelector<HTMLElement>('.app-header')")
    expect(consoleShellSource).toContain('--console-sticky-page-top:')
    expect(consoleShellSource).toContain('var(--console-header-height')
  })

  it('uses the shared header offset for page-level sticky controls', () => {
    expect(settingsViewSource).toMatch(/\.settings-tabs-shell\s*\{[^}]*top:\s*var\(--console-sticky-page-top,/s)
    expect(consoleAdminPagesSource).toContain('top: var(--console-sticky-page-top)')
    expect(emailVerificationSource).toContain('top: var(--console-sticky-page-top')
    expect(smsVerificationSource).toContain('top: var(--console-sticky-page-top')
    expect(channelStatusSource).not.toContain('sticky top-0 z-20')
    expect(channelStatusSource).toMatch(/\.console-channel-header\s*\{\s*top:\s*var\(--console-sticky-page-top,\s*0px\);/)
  })
})
