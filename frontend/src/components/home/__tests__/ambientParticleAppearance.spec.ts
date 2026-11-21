import { describe, expect, it } from 'vitest'
import { getAmbientCycle } from '../ambientFieldGeometry'
import { AMBIENT_PALETTES, getAmbientAppearance } from '../ambientParticleAppearance'

function appearance(seconds: number, isDark = true, reduced = false) {
  return getAmbientAppearance(seconds, isDark, reduced, getAmbientCycle(seconds))
}

describe('ambient particle appearance', () => {
  it('fades in once without repeating the entrance on each new shape', () => {
    expect(appearance(0).entry).toBe(0)
    let previous = 0
    for (let step = 0; step <= 20; step++) {
      const entry = appearance(step * 1.5 / 20).entry
      expect(entry).toBeGreaterThanOrEqual(previous)
      expect(entry).toBeLessThanOrEqual(1)
      previous = entry
    }
    expect(previous).toBe(1)
    for (const seconds of [1.5, 9, 18, 27, 36, 45, 54, 63, 99]) {
      expect(appearance(seconds).entry).toBe(1)
    }
  })

  it('keeps every appearance value finite and bounded for a complete seven-shape cycle', () => {
    for (let step = 0; step <= 2520; step++) {
      for (const isDark of [true, false]) {
        const value = appearance(step / 40, isDark)
        expect(Object.values(value).every(Number.isFinite)).toBe(true)
        for (const [key, scalar] of Object.entries(value)) {
          expect(scalar).toBeGreaterThanOrEqual(key === 'spin' ? -1 : 0)
          expect(scalar).toBeLessThanOrEqual(1)
        }
      }
    }
  })

  it('breathes visibly while scattered and stays steady during every portrait hold', () => {
    const scattered = { phase: 'scatter' as const, shape: 'lion' as const, reform: 0 }
    const values = Array.from({ length: 97 }, (_, index) =>
      getAmbientAppearance(10 + index / 20, true, false, scattered).breath
    )
    expect(Math.min(...values)).toBeGreaterThanOrEqual(0.67)
    expect(Math.max(...values)).toBeLessThanOrEqual(1)
    expect(Math.max(...values) - Math.min(...values)).toBeGreaterThan(0.25)
    expect(Math.min(...values)).toBeGreaterThan(0)
    for (const seconds of [4, 5, 6, 7, 13, 23, 32, 41, 50, 59]) {
      expect(appearance(seconds).breath).toBe(1)
    }
  })

  it('limits transition displacement to partially assembled points and reverses entry versus exit', () => {
    const reform = { phase: 'reform' as const, shape: 'lion' as const, reform: 0.5 }
    const entering = getAmbientAppearance(2.5, true, false, reform)
    const exiting = getAmbientAppearance(8.25, true, false, { ...reform, phase: 'scatter' })
    expect(entering.transition).toBeGreaterThan(0.9)
    expect(exiting.transition).toBeGreaterThan(0.9)
    expect(entering.spin * exiting.spin).toBeLessThan(0)
    for (const amount of [0, 1]) {
      const steady = getAmbientAppearance(2.5, true, false, { ...reform, reform: amount })
      expect(steady.transition).toBeCloseTo(0, 12)
      expect(steady.spin).toBeCloseTo(0, 12)
    }
  })

  it('has no visible discontinuity at phase and shape boundaries', () => {
    const epsilon = 0.000001
    for (let shape = 0; shape < 7; shape++) {
      for (const stage of [1.5, 3.5, 7.5, 9]) {
        const boundary = shape * 9 + stage
        const before = appearance(boundary - epsilon)
        const after = appearance(boundary + epsilon)
        for (const key of Object.keys(before) as Array<keyof typeof before>) {
          expect(Math.abs(after[key] - before[key])).toBeLessThan(0.0001)
        }
      }
    }
  })

  it.each([true, false])('remains fully visible and still under reduced motion in dark=%s', (isDark) => {
    const reference = appearance(0, isDark, true)
    expect(reference.entry).toBe(1)
    expect(reference.breath).toBe(1)
    expect(reference.transition).toBe(0)
    expect(reference.spin).toBeCloseTo(0, 12)
    for (const seconds of [0, 0.5, 2.5, 5, 8.25, 9, 23, 63, 3600]) {
      const value = appearance(seconds, isDark, true)
      for (const key of Object.keys(reference) as Array<keyof typeof reference>) {
        expect(value[key]).toBeCloseTo(reference[key], 12)
      }
    }
    expect(reference.fieldAlpha).toBeGreaterThan(0)
    expect(reference.portraitAlpha).toBeGreaterThan(0.8)
  })

  it('keeps scattered particles visible while giving assembled portraits stronger opacity in both themes', () => {
    const light = appearance(5, false)
    const dark = appearance(5, true)
    for (const value of [light, dark]) {
      expect(value.fieldAlpha).toBeGreaterThan(0.1)
      expect(value.portraitAlpha).toBeGreaterThan(0.8)
      expect(value.portraitAlpha - value.fieldAlpha).toBeGreaterThan(0.5)
    }
    expect(light.fieldAlpha).toBeGreaterThan(dark.fieldAlpha)
    expect(light.portraitAlpha).toBeGreaterThanOrEqual(dark.portraitAlpha)
  })

  it('reuses caller storage without mutating the shared cycle', () => {
    const cycle = getAmbientCycle(2.5)
    const originalCycle = { ...cycle }
    const output = appearance(0)
    const result = getAmbientAppearance(2.5, true, false, cycle, output)
    expect(result).toBe(output)
    expect(cycle).toEqual(originalCycle)
    expect(output.entry).toBe(1)
    expect(output.transition).toBeGreaterThan(0)
  })

  it('provides bounded warm and cool palettes with distinct shadow and highlight luminance', () => {
    const luminance = (rgb: readonly number[]) => rgb[0] * 0.2126 + rgb[1] * 0.7152 + rgb[2] * 0.0722
    for (const palette of Object.values(AMBIENT_PALETTES)) {
      for (const rgb of Object.values(palette)) {
        expect(rgb).toHaveLength(3)
        expect(rgb.every((channel) => Number.isFinite(channel) && channel >= 0 && channel <= 1)).toBe(true)
      }
      expect(luminance(palette.highlightWarm) - luminance(palette.shadowWarm)).toBeGreaterThan(0.1)
      expect(luminance(palette.highlightCool) - luminance(palette.shadowCool)).toBeGreaterThan(0.1)
      expect(palette.shadowWarm[0]).toBeGreaterThan(palette.shadowWarm[2])
      expect(palette.shadowCool[2]).toBeGreaterThan(palette.shadowCool[0])
    }
  })
})
