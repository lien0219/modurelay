import { AMBIENT_SHAPE_SECONDS, type AmbientCycle } from './ambientFieldGeometry'

export interface AmbientAppearance {
  entry: number
  breath: number
  transition: number
  spin: number
  fieldAlpha: number
  portraitAlpha: number
}

export const AMBIENT_PALETTES = {
  light: {
    shadowWarm: [0.12, 0.052, 0.018],
    highlightWarm: [0.48, 0.245, 0.055],
    shadowCool: [0.025, 0.065, 0.12],
    highlightCool: [0.255, 0.355, 0.44]
  },
  dark: {
    shadowWarm: [0.12, 0.047, 0.014],
    highlightWarm: [0.96, 0.67, 0.29],
    shadowCool: [0.045, 0.10, 0.155],
    highlightCool: [0.69, 0.81, 0.92]
  }
} as const

function smooth(value: number) {
  const t = Math.max(0, Math.min(1, value))
  return t * t * (3 - 2 * t)
}

/** Shared envelopes keep Canvas fallback and GPU motion on the same gentle rhythm. */
export function getAmbientAppearance(
  seconds: number,
  isDark: boolean,
  reducedMotion: boolean,
  cycle: AmbientCycle,
  out: AmbientAppearance = {
    entry: 1, breath: 1, transition: 0, spin: 0, fieldAlpha: 0, portraitAlpha: 0
  }
) {
  const time = Math.max(0, seconds)
  const reform = Math.max(0, Math.min(1, cycle.reform))
  const wave = 0.5 - Math.cos(time * Math.PI * 2 / 4.8) * 0.5
  out.entry = reducedMotion ? 1 : smooth(time / 1.05)
  out.breath = reducedMotion ? 1 : 1 - (1 - reform) * (0.32 - wave * 0.32)
  out.transition = reducedMotion ? 0 : Math.sin(Math.PI * reform) ** 2
  out.spin = out.transition * (time % AMBIENT_SHAPE_SECONDS < 7.5 ? -1 : 1)
  out.fieldAlpha = isDark ? 0.19 : 0.24
  out.portraitAlpha = isDark ? 0.90 : 0.94
  return out
}
