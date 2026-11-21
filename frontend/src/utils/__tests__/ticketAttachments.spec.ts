import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  MAX_TICKET_ATTACHMENT_BYTES,
  detectTicketImageMime,
  validateTicketImageFile,
} from '../ticketAttachments'

afterEach(() => {
  vi.unstubAllGlobals()
})

const signatures = {
  jpeg: new Uint8Array([0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10]),
  png: new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d]),
  webp: new Uint8Array([0x52, 0x49, 0x46, 0x46, 0x24, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50, 0x56, 0x50, 0x38, 0x58]),
}

function fileFor(type: keyof typeof signatures, sizeBytes?: number) {
  const padding = sizeBytes && sizeBytes > signatures[type].byteLength
    ? new Uint8Array(sizeBytes - signatures[type].byteLength)
    : new Uint8Array()
  return new File([signatures[type], padding], `image.${type === 'jpeg' ? 'jpg' : type}`, {
    type: `image/${type === 'jpeg' ? 'jpeg' : type}`,
  })
}

describe('ticket image attachment validation', () => {
  it('recognizes only JPEG, PNG, and WebP file signatures', () => {
    expect(detectTicketImageMime(signatures.jpeg)).toBe('image/jpeg')
    expect(detectTicketImageMime(signatures.png)).toBe('image/png')
    expect(detectTicketImageMime(signatures.webp)).toBe('image/webp')
    expect(detectTicketImageMime(new Uint8Array([0x47, 0x49, 0x46, 0x38]))).toBeNull()
  })

  it('rejects a file whose declared MIME does not match its bytes', async () => {
    const file = new File([signatures.png], 'image.jpg', { type: 'image/jpeg' })
    const decode = vi.fn()
    vi.stubGlobal('createImageBitmap', decode)

    await expect(validateTicketImageFile(file)).resolves.toBe('type')
    expect(decode).not.toHaveBeenCalled()
  })

  it('rejects files larger than two MiB before attempting image decoding', async () => {
    const file = fileFor('png', MAX_TICKET_ATTACHMENT_BYTES + 1)
    const decode = vi.fn()
    vi.stubGlobal('createImageBitmap', decode)

    await expect(validateTicketImageFile(file)).resolves.toBe('size')
    expect(decode).not.toHaveBeenCalled()
  })

  it.each(['jpeg', 'png', 'webp'] as const)('accepts matching, decodable %s images', async type => {
    const file = fileFor(type)
    const close = vi.fn()
    vi.stubGlobal('createImageBitmap', vi.fn().mockResolvedValue({ width: 1, height: 1, close }))

    await expect(validateTicketImageFile(file)).resolves.toBeNull()
    expect(close).toHaveBeenCalledOnce()
  })

  it('rejects decoded images above the supported dimension budget', async () => {
    const file = fileFor('png')
    vi.stubGlobal('createImageBitmap', vi.fn().mockResolvedValue({ width: 8192, height: 8192, close: vi.fn() }))

    await expect(validateTicketImageFile(file)).resolves.toBe('image')
  })

  it('rejects bytes that have an allowed signature but cannot be decoded', async () => {
    const file = fileFor('png')
    vi.stubGlobal('createImageBitmap', vi.fn().mockRejectedValue(new Error('decode failed')))

    await expect(validateTicketImageFile(file)).resolves.toBe('image')
  })
})
