import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { useSupportChatThread } from '@/components/support/useSupportChatThread'
import { parseSupportChatRetryAfter, visitorSupportChatAPI } from '@/api/supportChat'

enableAutoUnmount(afterEach)
afterEach(() => { vi.useRealTimers(); vi.unstubAllGlobals() })

function thread(read: () => Promise<null>) {
  return mount(defineComponent({ setup() { useSupportChatThread(() => true, read); return () => null } }))
}

describe('support polling recovery', () => {
  it('retains rate-limit headers even for an empty error body', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('null', { status: 429, headers: { 'Retry-After': '60' } })))
    await expect(visitorSupportChatAPI.get({})).rejects.toMatchObject({ status: 429, retry_after_seconds: 60 })
  })

  it('accepts both Retry-After formats and ignores invalid or elapsed values', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-12-04T00:00:00Z'))
    expect(parseSupportChatRetryAfter('60')).toBe(60)
    expect(parseSupportChatRetryAfter('Fri, 04 Dec 2026 00:01:00 GMT')).toBe(60)
    expect(parseSupportChatRetryAfter('invalid')).toBeUndefined()
    expect(parseSupportChatRetryAfter('Thu, 03 Dec 2026 00:00:00 GMT')).toBeUndefined()
  })

  it('honors Retry-After even when visibility refreshes the thread', async () => {
    vi.useFakeTimers()
    const read = vi.fn().mockRejectedValueOnce({ status: 429, retry_after_seconds: 60 }).mockResolvedValue(null)
    thread(read)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1000)
    document.dispatchEvent(new Event('visibilitychange'))
    await vi.advanceTimersByTimeAsync(58000)
    expect(read).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1000)
    expect(read).toHaveBeenCalledTimes(2)
  })

  it('backs off failures and recovers without overlapping reads', async () => {
    vi.useFakeTimers()
    const read = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue(null)
    thread(read)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(5999)
    expect(read).toHaveBeenCalledTimes(1)
    await vi.advanceTimersByTimeAsync(1)
    expect(read).toHaveBeenCalledTimes(2)
  })

  it('reduces idle reads while keeping the thread refreshed', async () => {
    vi.useFakeTimers()
    const read = vi.fn().mockResolvedValue(null)
    thread(read)
    await flushPromises()
    await vi.advanceTimersByTimeAsync(60000)
    expect(read.mock.calls.length).toBeLessThanOrEqual(8)
    expect(read.mock.calls.length).toBeGreaterThanOrEqual(5)
  })
})
