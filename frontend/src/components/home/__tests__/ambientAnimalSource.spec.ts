import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const ids = ['lion', 'tiger', 'leopard', 'elephant', 'eagle'] as const

function fixture() {
  const data = btoa(String.fromCharCode(...new Array<number>(30).fill(128)))
  return { shapes: Object.fromEntries(ids.map((id) => [id, { aspect: 1, data }])) }
}

beforeEach(() => { vi.resetModules() })
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('ambient animal source', () => {
  it('does not request or decode photos while importing and preparing the first text cloud', async () => {
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    const decode = vi.spyOn(window, 'atob')
    const source = await import('../ambientAnimalSource')
    const volume = await import('../ambientShapeVolume')
    const clouds = volume.getAmbientShapeClouds(1800)
    expect(source.getAmbientAnimalSource()).toBeNull()
    expect(volume.isAmbientShapeCloudReady(clouds, 'ai')).toBe(false)
    expect(clouds.ai.positions).toHaveLength(5400)
    expect(clouds.lion).toBe(clouds.ai)
    expect(volume.isAmbientShapeCloudReady(clouds, 'lion')).toBe(false)
    expect(fetch).not.toHaveBeenCalled()
    expect(decode).not.toHaveBeenCalled()
  })

  it('coalesces requests and reuses the successfully validated source', async () => {
    const original = fixture()
    const load = vi.fn(async () => original)
    const source = await import('../ambientAnimalSource')
    const first = source.loadAmbientAnimalSource(load)
    const second = source.loadAmbientAnimalSource(load)
    expect(second).toBe(first)
    await Promise.all([first, second])
    expect(load).toHaveBeenCalledOnce()
    expect(source.getAmbientAnimalSource()).toBe(original)
    await source.loadAmbientAnimalSource(load)
    expect(load).toHaveBeenCalledOnce()
  })

  it('loads a separately cached JSON asset through native response parsing', async () => {
    const original = fixture()
    const json = vi.fn(async () => original)
    const fetch = vi.fn(async () => ({ ok: true, json }))
    vi.stubGlobal('fetch', fetch)
    const source = await import('../ambientAnimalSource')
    await source.loadAmbientAnimalSource()
    expect(fetch).toHaveBeenCalledWith(expect.stringContaining('ambientAnimalClouds.json'), {
      cache: 'force-cache'
    })
    expect(json).toHaveBeenCalledOnce()
    expect(source.getAmbientAnimalSource()).toBe(original)
  })

  it('allows retry after a failed network response', async () => {
    const fetch = vi.fn(async () => ({ ok: false, json: vi.fn() }))
    vi.stubGlobal('fetch', fetch)
    const source = await import('../ambientAnimalSource')
    await expect(source.loadAmbientAnimalSource()).rejects.toThrow('Unable to load')
    expect(source.getAmbientAnimalSource()).toBeNull()
    const original = fixture()
    await source.loadAmbientAnimalSource(async () => original)
    expect(source.getAmbientAnimalSource()).toBe(original)
  })

  it.each([
    null,
    { shapes: {} },
    { shapes: { ...fixture().shapes, lion: { aspect: 0, data: 'AAAA' } } },
    { shapes: { ...fixture().shapes, lion: { aspect: 1, data: 'bad!' } } },
    { shapes: { ...fixture().shapes, lion: { aspect: 1, data: 'AAAA' } } }
  ])('rejects malformed planes without caching a partial source: %#', async (invalid) => {
    const source = await import('../ambientAnimalSource')
    await expect(source.loadAmbientAnimalSource(async () => invalid)).rejects.toThrow('Invalid ambient')
    expect(source.getAmbientAnimalSource()).toBeNull()
    await source.loadAmbientAnimalSource(async () => fixture())
    expect(source.getAmbientAnimalSource()).not.toBeNull()
  })

  it('decodes only the requested original animal and leaves later shapes lazy', async () => {
    const source = await import('../ambientAnimalSource')
    const volume = await import('../ambientShapeVolume')
    const clouds = volume.getAmbientShapeClouds(1800)
    const ai = clouds.ai
    expect(clouds.lion).toBe(ai)
    await source.loadAmbientAnimalSource(async () => fixture())
    const decode = vi.spyOn(window, 'atob')
    const lion = clouds.lion
    expect(lion).not.toBe(ai)
    expect(lion.positions).toHaveLength(5400)
    expect(decode).toHaveBeenCalledOnce()
    expect(volume.isAmbientShapeCloudReady(clouds, 'lion')).toBe(true)
    expect(volume.isAmbientShapeCloudReady(clouds, 'tiger')).toBe(false)
    expect(clouds.lion).toBe(lion)
    expect(decode).toHaveBeenCalledOnce()
  })
})
