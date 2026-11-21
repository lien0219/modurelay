import animalSourceUrl from './ambientAnimalClouds.json?url'
import type { AmbientShapeId } from './ambientShapePaths'

export type AmbientAnimalId = Exclude<AmbientShapeId, 'ai' | 'modurelay'>
export interface AmbientAnimalSource {
  shapes: Record<AmbientAnimalId, { aspect: number; data: string }>
}

const animals: AmbientAnimalId[] = ['lion', 'tiger', 'leopard', 'elephant', 'eagle']
let source: AmbientAnimalSource | null = null
let pending: Promise<void> | null = null

function validateSource(value: unknown): AmbientAnimalSource {
  const data = value as Partial<AmbientAnimalSource> | null
  if (!data || typeof data !== 'object' || !data.shapes) {
    throw new Error('Invalid ambient animal source')
  }
  for (const id of animals) {
    const shape = data.shapes[id]
    if (!shape || !Number.isFinite(shape.aspect) || shape.aspect <= 0 ||
      typeof shape.data !== 'string' || shape.data.length % 4 !== 0 ||
      !/^[A-Za-z0-9+/]+={0,2}$/.test(shape.data)) {
      throw new Error('Invalid ambient animal shape')
    }
    const padding = shape.data.endsWith('==') ? 2 : shape.data.endsWith('=') ? 1 : 0
    const bytes = shape.data.length * 3 / 4 - padding
    if (bytes < 10 || bytes % 10 !== 0) throw new Error('Invalid ambient animal planes')
  }
  return data as AmbientAnimalSource
}

async function fetchSource(): Promise<unknown> {
  const response = await fetch(animalSourceUrl, { cache: 'force-cache' })
  if (!response.ok) throw new Error('Unable to load ambient animal source')
  return response.json()
}

/** Native JSON parsing keeps the unmodified photo payload out of executable chunks. */
export function loadAmbientAnimalSource(load: () => Promise<unknown> = fetchSource): Promise<void> {
  if (source) return Promise.resolve()
  if (!pending) {
    pending = Promise.resolve().then(load).then((value) => {
      source = validateSource(value)
    }).finally(() => { pending = null })
  }
  return pending
}

export function getAmbientAnimalSource(): AmbientAnimalSource | null {
  return source
}
