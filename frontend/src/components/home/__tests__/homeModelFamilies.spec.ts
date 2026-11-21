import { describe, expect, it } from 'vitest'
import { getHomeModelFamilies } from '../homeModelFamilies'

describe('homepage model families', () => {
  it('groups international and Chinese text families in one text category', () => {
    const families = getHomeModelFamilies('text')
    expect(families).toHaveLength(20)
    expect(families.map(family => family.id)).toContain('openai')
    expect(families.map(family => family.id)).toContain('deepseek')
    expect(families.map(family => family.id)).toContain('qwen')
    expect(families.every(family => !('availableCount' in family))).toBe(true)
  })

  it('keeps video model families separate from text families', () => {
    const families = getHomeModelFamilies('video')
    expect(families.map(family => family.id)).toEqual([
      'sora', 'veo', 'seedance', 'wan', 'kling', 'hailuo', 'vidu', 'hunyuanvideo'
    ])
    expect(families.some(family => family.id === 'deepseek')).toBe(false)
  })
})
