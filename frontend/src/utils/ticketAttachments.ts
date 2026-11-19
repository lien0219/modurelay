export const MAX_TICKET_ATTACHMENT_COUNT = 2
export const MAX_TICKET_ATTACHMENT_BYTES = 2 * 1024 * 1024
export const MAX_TICKET_ATTACHMENT_PIXELS = 12_000_000
export const MAX_TICKET_ATTACHMENT_DIMENSION = 8192

export type TicketImageValidationError = 'size' | 'type' | 'image'
export type TicketImageMime = 'image/jpeg' | 'image/png' | 'image/webp'

export function detectTicketImageMime(bytes: Uint8Array): TicketImageMime | null {
  if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) return 'image/jpeg'
  if (bytes.length >= 8 && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47 &&
      bytes[4] === 0x0d && bytes[5] === 0x0a && bytes[6] === 0x1a && bytes[7] === 0x0a) return 'image/png'
  if (bytes.length >= 12 && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46 &&
      bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) return 'image/webp'
  return null
}

async function canDecodeImage(file: File): Promise<boolean> {
  const validDimensions = (width: number, height: number) =>
    width > 0 && height > 0 &&
    width <= MAX_TICKET_ATTACHMENT_DIMENSION && height <= MAX_TICKET_ATTACHMENT_DIMENSION &&
    width * height <= MAX_TICKET_ATTACHMENT_PIXELS

  if (typeof createImageBitmap === 'function') {
    const bitmap = await createImageBitmap(file)
    try {
      return validDimensions(bitmap.width, bitmap.height)
    } finally {
      bitmap.close()
    }
  }

  const url = URL.createObjectURL(file)
  try {
    const image = new Image()
    image.src = url
    if (typeof image.decode === 'function') {
      await image.decode()
      return validDimensions(image.naturalWidth, image.naturalHeight)
    }
    return await new Promise<boolean>(resolve => {
      image.onload = () => resolve(validDimensions(image.naturalWidth, image.naturalHeight))
      image.onerror = () => resolve(false)
    })
  } finally {
    URL.revokeObjectURL(url)
  }
}

function readBlobArrayBuffer(blob: Blob): Promise<ArrayBuffer> {
  if (typeof blob.arrayBuffer === 'function') return blob.arrayBuffer()
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => reader.result instanceof ArrayBuffer ? resolve(reader.result) : reject(new Error('Unsupported file result'))
    reader.onerror = () => reject(reader.error || new Error('Could not read file'))
    reader.readAsArrayBuffer(blob)
  })
}

export async function validateTicketImageFile(file: File): Promise<TicketImageValidationError | null> {
  if (file.size <= 0 || file.size > MAX_TICKET_ATTACHMENT_BYTES) return 'size'
  if (file.type !== 'image/jpeg' && file.type !== 'image/png' && file.type !== 'image/webp') return 'type'

  let header: Uint8Array
  try {
    header = new Uint8Array(await readBlobArrayBuffer(file.slice(0, 16)))
  } catch {
    return 'image'
  }
  if (detectTicketImageMime(header) !== file.type) return 'type'

  try {
    return await canDecodeImage(file) ? null : 'image'
  } catch {
    return 'image'
  }
}
