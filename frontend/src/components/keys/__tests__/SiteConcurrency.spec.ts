import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import SiteConcurrency from '../SiteConcurrency.vue'
import { getSiteConcurrency } from '@/api/siteConcurrency'
vi.mock('@/api/siteConcurrency', () => ({ getSiteConcurrency: vi.fn() }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } }) }))
const get = vi.mocked(getSiteConcurrency)
let wrapper: VueWrapper | undefined
function visible(hidden: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden })
  document.dispatchEvent(new Event('visibilitychange'))
}
beforeEach(() => {
  vi.useFakeTimers()
  visible(false)
  get.mockReset().mockResolvedValue({ enabled: true, available: true, value: 123, refresh_interval_seconds: 5 })
})
afterEach(() => { wrapper?.unmount(); wrapper = undefined; vi.useRealTimers() })
describe('site concurrency display', () => {
  it('fetches on opening and pauses for hidden documents, closed modals and unmount', async () => {
    wrapper = mount(SiteConcurrency, { props: { active: false } })
    expect(get).not.toHaveBeenCalled()
    await wrapper.setProps({ active: true }); await flushPromises()
    expect(wrapper.text()).toContain('123')
    visible(true); await vi.advanceTimersByTimeAsync(20000)
    expect(get).toHaveBeenCalledTimes(1)
    visible(false); await flushPromises()
    expect(get).toHaveBeenCalledTimes(2)
    await wrapper.setProps({ active: false }); await vi.advanceTimersByTimeAsync(10000)
    expect(get).toHaveBeenCalledTimes(2)
    wrapper.unmount(); wrapper = undefined
    visible(false); await vi.advanceTimersByTimeAsync(10000)
    expect(get).toHaveBeenCalledTimes(2)
  })
  it('retains a good number during temporary failure then expires independently of requests', async () => {
    wrapper = mount(SiteConcurrency, { props: { active: true } }); await flushPromises()
    get.mockRejectedValue(new Error('offline'))
    await vi.advanceTimersByTimeAsync(5000)
    expect(wrapper.text()).toContain('123')
    await vi.advanceTimersByTimeAsync(10000)
    expect(wrapper.text()).toContain('—')
    expect(wrapper.text()).not.toContain('123')
  })
  it('hides disabled values and stops until reopened', async () => {
    get.mockResolvedValue({ enabled: false, available: false, value: null, refresh_interval_seconds: 5 })
    wrapper = mount(SiteConcurrency, { props: { active: true } }); await flushPromises()
    expect(wrapper.find('[data-test=site-concurrency]').exists()).toBe(false)
    await vi.advanceTimersByTimeAsync(20000)
    visible(true); visible(false); await flushPromises()
    expect(get).toHaveBeenCalledTimes(1)
    await wrapper.setProps({ active: false }); await wrapper.setProps({ active: true }); await flushPromises()
    expect(get).toHaveBeenCalledTimes(2)
  })
  it('ignores a response from a previous opening', async () => {
    let resolve!: (value: Awaited<ReturnType<typeof getSiteConcurrency>>) => void
    get.mockImplementationOnce(() => new Promise(r => { resolve = r }))
    wrapper = mount(SiteConcurrency, { props: { active: true } }); await flushPromises()
    await wrapper.setProps({ active: false }); await wrapper.setProps({ active: true }); await flushPromises()
    resolve({ enabled: true, available: true, value: 999, refresh_interval_seconds: 5 }); await flushPromises()
    expect(wrapper.text()).toContain('123')
    expect(wrapper.text()).not.toContain('999')
  })
  it('does not refresh the freshness lease with unavailable or stale snapshots', async () => {
    wrapper = mount(SiteConcurrency, { props: { active: true } }); await flushPromises()
    get.mockResolvedValue({ enabled: true, available: false, value: null, refresh_interval_seconds: 5 })
    await vi.advanceTimersByTimeAsync(5000)
    expect(wrapper.text()).toContain('123')
    await vi.advanceTimersByTimeAsync(10000)
    expect(wrapper.text()).toContain('—')
    get.mockResolvedValue({ enabled: true, available: true, value: 999, updated_at: new Date(Date.now() - 60000).toISOString(), refresh_interval_seconds: 5 })
    await vi.advanceTimersByTimeAsync(5000)
    expect(wrapper.text()).not.toContain('999')
    expect(wrapper.text()).toContain('—')
  })
})
