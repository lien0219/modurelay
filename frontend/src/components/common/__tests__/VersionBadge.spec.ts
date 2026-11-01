import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createI18n } from 'vue-i18n'
import VersionBadge from '../VersionBadge.vue'
import { checkUpdates, getRollbackVersions, performUpdate, rollback, type VersionInfo } from '@/api/admin/system'
import { i18n } from '@/i18n'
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
  const clipboardLocaleMessages = i18n.global.getLocaleMessage('en')

  beforeEach(() => {
    setActivePinia(createPinia())
    vi.mocked(checkUpdates).mockReset()
    vi.mocked(getRollbackVersions).mockReset()
    vi.mocked(performUpdate).mockReset()
    vi.mocked(rollback).mockReset()
  })

  afterEach(() => {
    wrapper?.unmount()
    vi.unstubAllGlobals()
    i18n.global.setLocaleMessage('en', clipboardLocaleMessages)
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

  it('lets source deployments select a historical version and copy its commands', async () => {
    const command = 'git fetch origin tag v0.4.3\ngit switch --detach refs/tags/v0.4.3'
    const writeText = vi.fn().mockResolvedValue(undefined)
    vi.stubGlobal('isSecureContext', true)
    vi.stubGlobal('navigator', { clipboard: { writeText } })
    i18n.global.setLocaleMessage('en', { common: { copiedToClipboard: () => 'Copied' } })
    vi.mocked(getRollbackVersions).mockResolvedValueOnce({ versions: [
      { version: '0.4.3', published_at: '2026-10-30T00:00:00Z', method: 'host_command', deploy_command: command },
      { version: '0.4.2', method: 'host_command', deploy_command: 'git fetch origin tag v0.4.2' }
    ] })
    const badge = await openVersion(versionInfo({ build_type: 'source', deployment_mode: 'source' }))

    await badge.findAll('button').find(button => button.text() === '版本回退')!.trigger('click')
    await flushPromises()

    expect(badge.text()).toContain('v0.4.3')
    expect(badge.text()).toContain('v0.4.2')
    expect(badge.find('code').exists()).toBe(false)
    const version = badge.findAll('button').find(button => button.text().startsWith('v0.4.3'))!
    await version.trigger('click')

    expect(version.attributes('aria-pressed')).toBe('true')
    expect(badge.get('code').text()).toBe(command)
    expect(badge.text()).toContain('源码构建与启动命令')
    expect(badge.text()).not.toContain('回退将下载所选版本并替换当前程序')
    expect(badge.findAll('button').some(button => button.text().startsWith('回退到'))).toBe(false)
    await badge.get('button[title="复制"]').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith(command)
    expect(badge.get('button[aria-label="已复制"]').exists()).toBe(true)
    expect(performUpdate).not.toHaveBeenCalled()
    expect(rollback).not.toHaveBeenCalled()
  })

  it('retries source history loading when a newer release is available', async () => {
    vi.mocked(getRollbackVersions)
      .mockRejectedValueOnce(new Error('History unavailable'))
      .mockResolvedValueOnce({ versions: [
        { version: '0.4.3', method: 'host_command', deploy_command: 'git fetch origin tag v0.4.3' }
      ] })
    const badge = await openVersion(versionInfo({
      build_type: 'source', deployment_mode: 'source', has_update: true, latest_version: '0.4.5'
    }))

    await badge.findAll('button').find(button => button.text() === '版本回退')!.trigger('click')
    await flushPromises()
    expect(badge.text()).toContain('History unavailable')

    await badge.findAll('button').find(button => button.text() === '重试')!.trigger('click')
    await flushPromises()

    expect(badge.text()).not.toContain('History unavailable')
    expect(badge.text()).toContain('v0.4.3')
  })

  it('shows an empty history for source deployments without older releases', async () => {
    vi.mocked(getRollbackVersions).mockResolvedValueOnce({ versions: [] })
    const badge = await openVersion(versionInfo({ build_type: 'source', deployment_mode: 'source' }))

    await badge.findAll('button').find(button => button.text() === '版本回退')!.trigger('click')
    await flushPromises()

    expect(badge.text()).toContain('暂无可回退的版本')
    expect(badge.find('code').exists()).toBe(false)
  })

  it('keeps Docker history commands on the host deployment path', async () => {
    const command = './deploy-main.sh ghcr.io/lien0219/modurelay:main-v0.4.3'
    vi.mocked(getRollbackVersions).mockResolvedValueOnce({ versions: [
      { version: '0.4.3', method: 'host_command', deploy_command: command }
    ] })
    const badge = await openVersion(versionInfo())

    await badge.findAll('button').find(button => button.text() === '版本回退')!.trigger('click')
    await flushPromises()
    await badge.findAll('button').find(button => button.text() === 'v0.4.3')!.trigger('click')

    expect(badge.get('code').text()).toBe(command)
    expect(badge.text()).toContain('宿主机部署命令')
    expect(badge.text()).not.toContain('源码构建与启动命令')
    expect(rollback).not.toHaveBeenCalled()
  })

  it('keeps standalone binary rollback behind confirmation', async () => {
    vi.mocked(getRollbackVersions).mockResolvedValueOnce({ versions: [
      { version: '0.4.3', method: 'binary' }
    ] })
    const badge = await openVersion(versionInfo({ deployment_mode: 'binary' }))

    await badge.findAll('button').find(button => button.text() === '版本回退')!.trigger('click')
    await flushPromises()
    await badge.findAll('button').find(button => button.text() === 'v0.4.3')!.trigger('click')
    expect(badge.find('code').exists()).toBe(false)
    await badge.findAll('button').find(button => button.text().startsWith('回退到'))!.trigger('click')

    expect(badge.getComponent({ name: 'ConfirmDialog' }).props('show')).toBe(true)
    expect(rollback).not.toHaveBeenCalled()
  })
})
