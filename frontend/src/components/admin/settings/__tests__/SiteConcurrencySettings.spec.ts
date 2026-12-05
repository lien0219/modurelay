import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import SiteConcurrencySettings from '../SiteConcurrencySettings.vue'
import * as api from '@/api/siteConcurrency'
vi.mock('@/api/siteConcurrency', () => ({ getSiteConcurrencySettings: vi.fn(), saveSiteConcurrencySettings: vi.fn(), previewSiteConcurrency: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
const config = { enabled: false, off_peak_min: 0, off_peak_max: 0, peak_min: 0, peak_max: 0, peak_start: '18:00', peak_end: '02:00', refresh_interval_seconds: 5 }
let wrapper: VueWrapper | undefined
beforeEach(() => {
  vi.useFakeTimers(); vi.clearAllMocks()
  Object.defineProperty(document, 'hidden', { configurable: true, value: false })
  vi.mocked(api.getSiteConcurrencySettings).mockResolvedValue({ ...config, timezone: 'UTC' })
  vi.mocked(api.saveSiteConcurrencySettings).mockImplementation(async value => ({ ...value, timezone: 'UTC' }))
  vi.mocked(api.previewSiteConcurrency).mockResolvedValue({ base: 0, actual: 3, value: 3, peak: false, available: true, updated_at: '2026-12-06T00:00:00Z', timezone: 'UTC', refresh_interval_seconds: 5 })
})
afterEach(() => { wrapper?.unmount(); wrapper = undefined; vi.useRealTimers() })
describe('site concurrency settings', () => {
  it.each([
    ['peak_max', 1_000_000_001],
    ['peak_min', -1],
    ['peak_end', '18:00'],
    ['off_peak_min', ''],
    ['refresh_interval_seconds', 301],
  ])('blocks saving and previewing invalid %s values', async (field, value) => {
    wrapper = mount(SiteConcurrencySettings, { props: { active: true } }); await flushPromises()
    const calls = vi.mocked(api.previewSiteConcurrency).mock.calls.length
    await wrapper.get(`[data-test=${field}]`).setValue(value)
    await wrapper.get('[data-test=save-concurrency]').trigger('click'); await flushPromises()
    await vi.advanceTimersByTimeAsync(10000)
    expect(api.saveSiteConcurrencySettings).not.toHaveBeenCalled()
    expect(api.previewSiteConcurrency).toHaveBeenCalledTimes(calls)
    expect(wrapper.get(`[data-test=${field}]`).attributes('aria-invalid')).toBe('true')
  })
  it('rejects invalid integer ranges and accepts overnight windows on explicit save only', async () => {
    wrapper = mount(SiteConcurrencySettings, { props: { active: true } }); await flushPromises()
    await wrapper.get('[data-test=off_peak_min]').setValue(5)
    await wrapper.get('[data-test=save-concurrency]').trigger('click'); await flushPromises()
    expect(api.saveSiteConcurrencySettings).not.toHaveBeenCalled()
    expect(wrapper.find('[role=alert]').exists()).toBe(true)
    await wrapper.get('[data-test=off_peak_max]').setValue(10)
    await wrapper.get('[data-test=refresh_interval_seconds]').setValue(1.5)
    await wrapper.get('[data-test=save-concurrency]').trigger('click')
    expect(api.saveSiteConcurrencySettings).not.toHaveBeenCalled()
    await wrapper.get('[data-test=refresh_interval_seconds]').setValue(5)
    expect(api.saveSiteConcurrencySettings).not.toHaveBeenCalled()
    await wrapper.get('[data-test=save-concurrency]').trigger('click'); await flushPromises()
    expect(api.saveSiteConcurrencySettings).toHaveBeenCalledWith({ ...config, off_peak_min: 5, off_peak_max: 10 }, expect.any(AbortSignal))
    expect(wrapper.find('form').exists()).toBe(false)
  })
  it('previews unsaved drafts, preserves them across tab changes and polls only while visible', async () => {
    wrapper = mount(SiteConcurrencySettings, { props: { active: true } }); await flushPromises()
    await wrapper.get('[data-test=peak_max]').setValue(100); await flushPromises()
    await wrapper.get('[data-test=preview-concurrency]').trigger('click'); await flushPromises()
    expect(api.previewSiteConcurrency).toHaveBeenLastCalledWith(expect.objectContaining({ config: { ...config, peak_max: 100 } }), expect.any(AbortSignal))
    expect(api.saveSiteConcurrencySettings).not.toHaveBeenCalled()
    await wrapper.setProps({ active: false })
    const calls = vi.mocked(api.previewSiteConcurrency).mock.calls.length
    await vi.advanceTimersByTimeAsync(20000)
    expect(api.previewSiteConcurrency).toHaveBeenCalledTimes(calls)
    await wrapper.setProps({ active: true }); await flushPromises()
    expect((wrapper.get('[data-test=peak_max]').element as HTMLInputElement).value).toBe('100')
    expect(api.getSiteConcurrencySettings).toHaveBeenCalledTimes(1)
  })
  it('ignores late preview responses after draft edits and pauses while hidden', async () => {
    let resolve!: (value: Awaited<ReturnType<typeof api.previewSiteConcurrency>>) => void
    vi.mocked(api.previewSiteConcurrency).mockImplementationOnce(() => new Promise(r => { resolve = r }))
    wrapper = mount(SiteConcurrencySettings, { props: { active: true } }); await flushPromises()
    const firstSignal = vi.mocked(api.previewSiteConcurrency).mock.calls[0][1]!
    await wrapper.get('[data-test=peak_max]').setValue(100); await flushPromises()
    expect(firstSignal.aborted).toBe(true)
    resolve({ base: 999, actual: 0, value: 999, peak: false, available: true, updated_at: '2026-12-06T00:00:00Z', timezone: 'UTC', refresh_interval_seconds: 5 }); await flushPromises()
    expect(wrapper.text()).not.toContain('999')
    Object.defineProperty(document, 'hidden', { configurable: true, value: true })
    document.dispatchEvent(new Event('visibilitychange'))
    const calls = vi.mocked(api.previewSiteConcurrency).mock.calls.length
    await vi.advanceTimersByTimeAsync(20000)
    expect(api.previewSiteConcurrency).toHaveBeenCalledTimes(calls)
    Object.defineProperty(document, 'hidden', { configurable: true, value: false })
    document.dispatchEvent(new Event('visibilitychange')); await flushPromises()
    expect(api.previewSiteConcurrency).toHaveBeenCalledTimes(calls + 1)
  })
  it('uses previous preview state only for unchanged drafts and preserves edits after save failure', async () => {
    wrapper = mount(SiteConcurrencySettings, { props: { active: true } }); await flushPromises()
    await vi.advanceTimersByTimeAsync(5000)
    expect(api.previewSiteConcurrency).toHaveBeenLastCalledWith(expect.objectContaining({ previous_base: 0, previous_at: '2026-12-06T00:00:00Z' }), expect.any(AbortSignal))
    await wrapper.get('[data-test=peak_max]').setValue(8); await flushPromises()
    expect(api.previewSiteConcurrency).toHaveBeenLastCalledWith({ config: { ...config, peak_max: 8 } }, expect.any(AbortSignal))
    vi.mocked(api.saveSiteConcurrencySettings).mockRejectedValueOnce(new Error('offline'))
    await wrapper.get('[data-test=save-concurrency]').trigger('click'); await flushPromises()
    expect(wrapper.text()).toContain('siteConcurrency.saveError')
    expect((wrapper.get('[data-test=peak_max]').element as HTMLInputElement).value).toBe('8')
  })
})
