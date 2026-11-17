import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runInNewContext } from 'node:vm'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { syncThemeMode, useThemeMode } from '@/composables/useThemeMode'

const frontendRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
const indexSource = readFileSync(resolve(frontendRoot, 'index.html'), 'utf8')
const mainSource = readFileSync(resolve(frontendRoot, 'src/main.ts'), 'utf8')
const globalStyles = readFileSync(resolve(frontendRoot, 'src/style.css'), 'utf8')
const sharedTheme = useThemeMode()
let canvasStyle: HTMLStyleElement | undefined

function earlyThemeScript() {
  const match = indexSource.match(/<script\b[^>]*id="initial-theme"[^>]*>([\s\S]*?)<\/script>/u)
  expect(match, 'the theme must apply synchronously in the HTML head').not.toBeNull()
  return match![1]
}

function mainThemeScript() {
  const match = mainSource.match(/function initThemeClass\(\) \{[\s\S]*?\n\}/u)
  expect(match).not.toBeNull()
  return `${match![0]}\ninitThemeClass()`
}

function runThemeScript(source: string, savedTheme: string | null) {
  runInNewContext(source, {
    document,
    localStorage: { getItem: () => savedTheme },
    syncThemeMode
  })
  return document.documentElement.classList.contains('dark')
}

describe('first paint theme initialization', () => {
  beforeEach(() => {
    document.documentElement.className = 'unrelated-page-class'
    syncThemeMode(false)
  })

  afterEach(() => {
    canvasStyle?.remove()
    canvasStyle = undefined
    document.documentElement.className = ''
    syncThemeMode(false)
  })

  it('places a nonce protected synchronous script before styles and the application bundle', () => {
    const html = new DOMParser().parseFromString(indexSource, 'text/html')
    const script = html.head.querySelector('#initial-theme')
    expect(script).not.toBeNull()
    expect(script!.getAttribute('nonce')).toBe('__CSP_NONCE_VALUE__')
    expect(script!.hasAttribute('src')).toBe(false)
    expect(script!.getAttribute('type')).not.toBe('module')
    expect(script!.hasAttribute('defer')).toBe(false)
    expect(script!.hasAttribute('async')).toBe(false)
    expect(indexSource.indexOf('id="initial-theme"')).toBeLessThan(indexSource.indexOf('<style'))
    expect(indexSource.indexOf('id="initial-theme"')).toBeLessThan(indexSource.indexOf('type="module"'))
  })

  it.each([
    { saved: null, dark: true },
    { saved: 'light', dark: false },
    { saved: 'dark', dark: true },
    { saved: 'unknown', dark: true }
  ])('keeps the early and mounted theme consistent for saved=$saved', ({ saved, dark }) => {
    document.documentElement.classList.toggle('dark', !dark)
    expect(runThemeScript(earlyThemeScript(), saved)).toBe(dark)
    expect(document.documentElement.classList.contains('unrelated-page-class')).toBe(true)
    expect(runThemeScript(mainThemeScript(), saved)).toBe(dark)
    expect(sharedTheme.value).toBe(dark)
  })

  it.each(['storage access', 'storage read'])('falls back to dark when %s throws', (failure) => {
    for (const script of [mainThemeScript, earlyThemeScript]) {
      document.documentElement.classList.remove('dark')
      const sandbox = { document, syncThemeMode }
      Object.defineProperty(sandbox, 'localStorage', {
        get() {
          if (failure === 'storage access') throw new DOMException('Storage disabled', 'SecurityError')
          return { getItem: () => { throw new DOMException('Storage disabled', 'SecurityError') } }
        }
      })
      expect(() => runInNewContext(script(), sandbox)).not.toThrow()
      expect(document.documentElement.classList.contains('dark')).toBe(true)
      expect(document.documentElement.classList.contains('unrelated-page-class')).toBe(true)
    }
    expect(sharedTheme.value).toBe(true)
  })

  it('uses the global canvas backgrounds before the app CSS arrives without styling app surfaces', () => {
    const html = new DOMParser().parseFromString(indexSource, 'text/html')
    expect(html.documentElement.classList.contains('dark')).toBe(true)
    const earlyStyle = html.head.querySelector('#initial-theme-canvas')
    expect(earlyStyle).not.toBeNull()
    canvasStyle = document.createElement('style')
    canvasStyle.textContent = earlyStyle!.textContent
    document.head.append(canvasStyle)
    const lightBackground = globalStyles.match(/:root\s*\{[\s\S]*?--color-bg:\s*([^;]+);/u)![1].trim()
    const darkBackground = globalStyles.match(/\.dark\s*\{[\s\S]*?--color-bg:\s*([^;]+);/u)![1].trim()
    const asRgb = (value: string) => {
      const color = document.createElement('i')
      color.style.backgroundColor = value
      return color.style.backgroundColor
    }
    document.documentElement.classList.add('dark')
    expect(getComputedStyle(document.documentElement).backgroundColor).toBe(asRgb(darkBackground))
    document.documentElement.classList.remove('dark')
    expect(getComputedStyle(document.documentElement).backgroundColor).toBe(asRgb(lightBackground))
    expect(getComputedStyle(document.body).backgroundColor).toBe('rgba(0, 0, 0, 0)')
    expect(canvasStyle.textContent).not.toContain('!important')
  })
})
