import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick, ref } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import type { ModelPlazaResponse } from '@/api/modelPlaza'
import { useHomeModelCatalog } from '../useHomeModelCatalog'

const getModelPlaza = vi.hoisted(() => vi.fn())
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza }))

type Observer = { callback: IntersectionObserverCallback; observe: ReturnType<typeof vi.fn>; disconnect: ReturnType<typeof vi.fn> }
const observers: Observer[] = []
const wrappers: VueWrapper[] = []
const response: ModelPlazaResponse = { description: 'Published catalog', groups: [] }

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no })
  return { promise, resolve, reject }
}

function mountCatalog(options: { enabled?: boolean; canRead?: boolean; identity?: string; secondary?: boolean } = {}) {
  const enabled = ref(options.enabled ?? true)
  const canRead = ref(options.canRead ?? true)
  const identity = ref(options.identity ?? 'user:1')
  const showRoot = ref(true)
  const showSecondaryRoot = ref(options.secondary ?? false)
  let result!: ReturnType<typeof useHomeModelCatalog>
  const wrapper = mount(defineComponent({
    setup() {
      const root = ref<HTMLElement | null>(null)
      const secondaryRoot = ref<HTMLElement | null>(null)
      result = useHomeModelCatalog(root, enabled, canRead, options.identity === undefined ? undefined : identity, options.secondary ? secondaryRoot : undefined)
      return { root, showRoot, secondaryRoot, showSecondaryRoot }
    },
    template: '<section v-if="showRoot" ref="root" data-primary /><section v-if="showSecondaryRoot" ref="secondaryRoot" data-secondary />'
  }))
  wrappers.push(wrapper)
  return { wrapper, result, enabled, canRead, showRoot, showSecondaryRoot, identity }
}

async function approach(observer = observers.at(-1)!) {
  observer.callback([{ isIntersecting: true }] as IntersectionObserverEntry[], {} as IntersectionObserver)
  await flushPromises()
}

beforeEach(() => {
  getModelPlaza.mockReset().mockResolvedValue(response)
  observers.length = 0
  vi.stubGlobal('IntersectionObserver', class {
    callback: IntersectionObserverCallback
    observe = vi.fn()
    disconnect = vi.fn()
    constructor(callback: IntersectionObserverCallback) {
      this.callback = callback
      observers.push(this)
    }
  })
})

afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  vi.unstubAllGlobals()
})

describe('useHomeModelCatalog', () => {
  it('defers a single catalog read until its own section approaches the viewport', async () => {
    const { result } = mountCatalog()
    expect(result.status.value).toBe('idle')
    expect(result.catalog.value).toBeNull()
    expect(getModelPlaza).not.toHaveBeenCalled()
    observers[0]!.callback([{ isIntersecting: false }] as IntersectionObserverEntry[], {} as IntersectionObserver)
    expect(getModelPlaza).not.toHaveBeenCalled()
    await approach()
    expect(result.catalog.value).toEqual(response)
    expect(result.status.value).toBe('ready')
    await approach()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(observers[0]!.disconnect).toHaveBeenCalled()
  })

  it('passes an abort signal and exposes the pending state', async () => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { result } = mountCatalog()
    await approach()
    expect(result.status.value).toBe('loading')
    expect(getModelPlaza.mock.calls[0]![0].signal).toBeInstanceOf(AbortSignal)
    request.resolve(response)
    await flushPromises()
    expect(result.status.value).toBe('ready')
  })

  it('does not fetch in disabled custom home modes or when anonymous access is blocked', async () => {
    const disabled = mountCatalog({ enabled: false })
    const blocked = mountCatalog({ canRead: false })
    await disabled.result.reload()
    await blocked.result.reload()
    expect(getModelPlaza).not.toHaveBeenCalled()
    expect(observers).toHaveLength(0)
    expect(disabled.result.catalog.value).toBeNull()
    expect(blocked.result.catalog.value).toBeNull()
  })

  it('does not let a reload bypass the initial viewport gate', async () => {
    const { result } = mountCatalog()
    await result.reload()
    expect(getModelPlaza).not.toHaveBeenCalled()
  })

  it('loads on mount when IntersectionObserver is unavailable', async () => {
    vi.stubGlobal('IntersectionObserver', undefined)
    const { result } = mountCatalog()
    await flushPromises()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(result.status.value).toBe('ready')
    expect(result.catalog.value).toEqual(response)
  })

  it('does not automatically repeat failed public reads', async () => {
    getModelPlaza.mockRejectedValue(new Error('catalog unavailable'))
    const { result } = mountCatalog()
    await approach()
    expect(result.status.value).toBe('unavailable')
    expect(result.catalog.value).toBeNull()
    await approach()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    getModelPlaza.mockResolvedValue(response)
    await result.reload()
    expect(getModelPlaza).toHaveBeenCalledTimes(2)
    expect(result.status.value).toBe('ready')
  })

  it('deduplicates manual reloads while a catalog request is pending', async () => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { result } = mountCatalog()
    await approach()
    const reloads = [result.reload(), result.reload()]
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    request.resolve(response)
    await Promise.all(reloads)
    expect(result.status.value).toBe('ready')
  })

  it('clears personalized content immediately when read permission changes', async () => {
    const { result, canRead } = mountCatalog()
    await approach()
    expect(result.catalog.value).toEqual(response)
    canRead.value = false
    await nextTick()
    expect(result.catalog.value).toBeNull()
    expect(result.status.value).toBe('unavailable')
    canRead.value = true
    await nextTick()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    await approach()
    expect(getModelPlaza).toHaveBeenCalledTimes(2)
  })

  it('aborts a pending read and ignores its late success when the official homepage is disabled', async () => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { result, enabled } = mountCatalog()
    await approach()
    const signal: AbortSignal = getModelPlaza.mock.calls[0]![0].signal
    enabled.value = false
    await nextTick()
    expect(signal.aborted).toBe(true)
    request.resolve(response)
    await flushPromises()
    expect(result.catalog.value).toBeNull()
    expect(result.status.value).toBe('idle')
  })

  it('does not restore a previous generation after permissions are revoked and restored', async () => {
    const oldRequest = deferred<ModelPlazaResponse>()
    const currentRequest = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValueOnce(oldRequest.promise).mockReturnValueOnce(currentRequest.promise)
    const { result, canRead } = mountCatalog()
    await approach()
    canRead.value = false
    canRead.value = true
    await nextTick()
    await approach()
    const current = { description: 'New context', groups: [] }
    currentRequest.resolve(current)
    await flushPromises()
    oldRequest.resolve(response)
    await flushPromises()
    expect(result.catalog.value).toEqual(current)
    expect(result.status.value).toBe('ready')
  })

  it('ignores a pending observer delivery after unmount and aborts pending reads', async () => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { wrapper, result } = mountCatalog()
    const observer = observers[0]!
    await approach(observer)
    const signal: AbortSignal = getModelPlaza.mock.calls[0]![0].signal
    wrapper.unmount()
    expect(signal.aborted).toBe(true)
    await approach(observer)
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    request.resolve(response)
    await flushPromises()
    expect(result.catalog.value).toBeNull()
    expect(result.status.value).toBe('idle')
  })

  it('clears the catalog when its target section is removed', async () => {
    const { result, showRoot } = mountCatalog()
    await approach()
    showRoot.value = false
    await nextTick()
    expect(result.catalog.value).toBeNull()
    expect(result.status.value).toBe('idle')
  })

  it('removes personalized data on logout even when the public catalog is still readable', async () => {
    const publicRequest = deferred<ModelPlazaResponse>()
    getModelPlaza.mockResolvedValueOnce(response).mockReturnValueOnce(publicRequest.promise)
    const { result, identity, canRead } = mountCatalog({ identity: 'user:1' })
    await approach()
    expect(result.catalog.value).toEqual(response)
    identity.value = 'public'
    expect(canRead.value).toBe(true)
    expect(result.catalog.value).toBeNull()
    await flushPromises()
    expect(getModelPlaza).toHaveBeenCalledTimes(2)
    const publicCatalog = { description: 'Public catalog', groups: [] }
    publicRequest.resolve(publicCatalog)
    await flushPromises()
    expect(result.catalog.value).toEqual(publicCatalog)
  })

  it('aborts a previous user read and refetches the already approached section for the new identity', async () => {
    const oldRequest = deferred<ModelPlazaResponse>()
    const newRequest = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValueOnce(oldRequest.promise).mockReturnValueOnce(newRequest.promise)
    const { result, identity } = mountCatalog({ identity: 'user:1' })
    await approach()
    const oldSignal: AbortSignal = getModelPlaza.mock.calls[0]![0].signal
    identity.value = 'user:2'
    expect(oldSignal.aborted).toBe(true)
    await flushPromises()
    expect(getModelPlaza).toHaveBeenCalledTimes(2)
    const next = { description: 'User 2 catalog', groups: [] }
    newRequest.resolve(next)
    await flushPromises()
    oldRequest.resolve(response)
    await flushPromises()
    expect(result.catalog.value).toEqual(next)
    expect(result.status.value).toBe('ready')
  })

  it('reads the catalog when only the second section approaches the viewport', async () => {
    const { result, wrapper } = mountCatalog({ secondary: true })
    const observer = observers.at(-1)!
    expect(observer.observe).toHaveBeenCalledTimes(2)
    expect(observer.observe).toHaveBeenCalledWith(wrapper.get('[data-primary]').element)
    expect(observer.observe).toHaveBeenCalledWith(wrapper.get('[data-secondary]').element)
    observer.callback([
      { target: wrapper.get('[data-primary]').element, isIntersecting: false },
      { target: wrapper.get('[data-secondary]').element, isIntersecting: true }
    ] as IntersectionObserverEntry[], {} as IntersectionObserver)
    await flushPromises()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(result.catalog.value).toEqual(response)
  })

  it('shares one automatic read between both approaching sections', async () => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { result, wrapper } = mountCatalog({ secondary: true })
    const observer = observers.at(-1)!
    const entries = [
      { target: wrapper.get('[data-primary]').element, isIntersecting: true },
      { target: wrapper.get('[data-secondary]').element, isIntersecting: true }
    ] as IntersectionObserverEntry[]
    observer.callback(entries, {} as IntersectionObserver)
    observer.callback(entries, {} as IntersectionObserver)
    await flushPromises()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(observer.disconnect).toHaveBeenCalled()
    request.resolve(response)
    await flushPromises()
    observer.callback(entries, {} as IntersectionObserver)
    await flushPromises()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(result.catalog.value).toEqual(response)
  })

  it('can still observe and load the second section when the first section is removed', async () => {
    const { result, showRoot } = mountCatalog({ secondary: true })
    showRoot.value = false
    await nextTick()
    expect(observers.at(-1)!.observe).toHaveBeenCalledTimes(1)
    await approach()
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(result.catalog.value).toEqual(response)
  })

  it.each(['primary', 'secondary'])('aborts and clears both-section state when the %s target changes', async target => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { result, showRoot, showSecondaryRoot } = mountCatalog({ secondary: true })
    const oldObserver = observers.at(-1)!
    await approach(oldObserver)
    const signal: AbortSignal = getModelPlaza.mock.calls[0]![0].signal
    if (target === 'primary') showRoot.value = false
    else showSecondaryRoot.value = false
    await nextTick()
    expect(signal.aborted).toBe(true)
    expect(oldObserver.disconnect).toHaveBeenCalled()
    expect(result.catalog.value).toBeNull()
    expect(result.status.value).toBe('idle')
    await approach(oldObserver)
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    request.resolve(response)
    await flushPromises()
    expect(result.catalog.value).toBeNull()
    getModelPlaza.mockResolvedValue(response)
    await approach()
    expect(getModelPlaza).toHaveBeenCalledTimes(2)
    expect(result.catalog.value).toEqual(response)
  })

  it('disconnects and aborts the shared read when both-section owners unmount', async () => {
    const request = deferred<ModelPlazaResponse>()
    getModelPlaza.mockReturnValue(request.promise)
    const { result, wrapper } = mountCatalog({ secondary: true })
    const observer = observers.at(-1)!
    await approach(observer)
    const signal: AbortSignal = getModelPlaza.mock.calls[0]![0].signal
    wrapper.unmount()
    expect(observer.disconnect).toHaveBeenCalled()
    expect(signal.aborted).toBe(true)
    request.resolve(response)
    await flushPromises()
    await approach(observer)
    expect(getModelPlaza).toHaveBeenCalledTimes(1)
    expect(result.catalog.value).toBeNull()
    expect(result.status.value).toBe('idle')
  })
})
