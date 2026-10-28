import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import VersionBadge from '../VersionBadge.vue'
import { checkUpdates, type VersionInfo } from '@/api/admin/system'
import zh from '@/i18n/locales/zh/misc'
import en from '@/i18n/locales/en/misc'

vi.mock('@/stores', async () => ({
  useAuthStore: () => ({ isAdmin: true }),
  useAppStore: (await import('@/stores/app')).useAppStore
}))

vi.mock('@/api/admin/system', () => ({
  default: {},
  checkUpdates: vi.fn(),
  createSystemOperationKey: vi.fn(),
  performUpdate: vi.fn(),
  restartService: vi.fn(),
  getRollbackVersions: vi.fn(),
  rollback: vi.fn()
}))

function versionInfo(overrides: Partial<VersionInfo> = {}): VersionInfo {
  return {
    current_version: '0.4.4',
    latest_version: '0.4.4',
    has_update: false,
    cached: false,
    build_type: 'release',
    deployment_mode: 'docker',
    ...overrides
  }
}

// The runtime-only i18n build expects compiled message functions.
function messages(locale: typeof zh | typeof en) {
  return {
    version: Object.fromEntries(Object.entries(locale.version).map(([key, value]) => [key, () => value]))
  }
}

describe('VersionBadge version checks', () => {
  let wrapper: VueWrapper | undefined

  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(checkUpdates).mockReset()
  })

  afterEach(() => {
    wrapper?.unmount()
  })

  async function openVersion(info: VersionInfo, locale = 'zh') {
    vi.mocked(checkUpdates).mockResolvedValueOnce(info)
    wrapper = mount(VersionBadge, {
      global: {
        plugins: [createI18n({ legacy: false, locale, messages: { zh: messages(zh), en: messages(en) } })],
        stubs: { Icon: true, ConfirmDialog: true, TotpStepUpDialog: true }
      }
    })
    await flushPromises()
    await wrapper.get('button[aria-haspopup="menu"]').trigger('click')
    return wrapper
  }

  it.each([
    ['GHCR token endpoint returned 401', '版本源认证失败'],
    ['GHCR tags endpoint returned 401', '版本源认证失败'],
    ['GHCR token endpoint returned 403', '无权读取版本源'],
    ['GHCR tags endpoint returned 403', '无权读取版本源'],
    ['GHCR credentials incomplete: configure both UPDATE_GHCR_USERNAME and UPDATE_GHCR_TOKEN', '版本源凭据配置不完整'],
    ['Using cached data: GHCR token endpoint returned 401', '版本源认证失败'],
    ['Get "https://user:fixture-password@example.test": connection failed', '暂时无法检查版本']
  ])('shows an actionable message for %s', async (warning, expected) => {
    const badge = await openVersion(versionInfo({ warning }))

    expect(badge.get('[role="alert"]').text()).toContain(expected)
    expect(badge.text()).toContain('版本检查失败')
    expect(badge.text()).not.toContain(warning)
    expect(badge.text()).not.toContain('fixture-password')
    expect(badge.text()).not.toContain('已是最新版本')
  })

  it('localizes the warning in English', async () => {
    const badge = await openVersion(versionInfo({ warning: 'GHCR token endpoint returned 401' }), 'en')

    expect(badge.get('[role="alert"]').text()).toContain('Version source authentication failed')
  })

  it('does not present cached update data as a successful check', async () => {
    const badge = await openVersion(versionInfo({
      cached: true,
      has_update: true,
      latest_version: '0.4.5',
      warning: 'Using cached data: GHCR tags endpoint returned 403'
    }))

    expect(badge.text()).toContain('版本检查失败')
    expect(badge.text()).not.toContain('已是最新版本')
    expect(badge.text()).not.toContain('生产镜像 v0.4.5 可用')
  })

  it('retries with a fresh check and clears the warning only after success', async () => {
    const badge = await openVersion(versionInfo({ warning: 'GHCR token endpoint returned 401' }))
    vi.mocked(checkUpdates).mockResolvedValueOnce(versionInfo())

    await badge.findAll('button').find(button => button.text() === '重试')!.trigger('click')
    await flushPromises()

    expect(checkUpdates).toHaveBeenLastCalledWith(true)
    expect(badge.find('[role="alert"]').exists()).toBe(false)
    expect(badge.text()).toContain('已是最新版本')
  })

  it('still presents a successfully verified newer Docker image', async () => {
    const badge = await openVersion(versionInfo({ has_update: true, latest_version: '0.4.5' }))

    expect(badge.text()).toContain('最新版本: v0.4.5')
    expect(badge.text()).not.toContain('版本检查失败')
    expect(badge.text()).not.toContain('已是最新版本')
  })
})
