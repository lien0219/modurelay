import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runInNewContext } from 'node:vm'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const testRoot = dirname(fileURLToPath(import.meta.url))
const source = readFileSync(resolve(testRoot, '../../../index.html'), 'utf8')
const main = readFileSync(resolve(testRoot, '../../main.ts'), 'utf8')

describe('startup feedback before the application bundle is ready', () => {
  const reload = vi.fn()

  beforeEach(() => {
    const html = new DOMParser().parseFromString(source, 'text/html')
    document.body.innerHTML = html.body.innerHTML
    runInNewContext(html.querySelector('#startup-feedback')!.textContent!, {
      document,
      window: {
        addEventListener: window.addEventListener.bind(window),
        removeEventListener: window.removeEventListener.bind(window),
        location: { reload }
      }
    })
  })

  afterEach(() => {
    window.dispatchEvent(new Event('modurelay:ready'))
    document.body.innerHTML = ''
    reload.mockClear()
  })

  it('provides local themed feedback before any JavaScript application code loads', () => {
    const html = new DOMParser().parseFromString(source, 'text/html')
    expect(html.querySelector('#app #startup-shell[role="status"]')).not.toBeNull()
    expect(html.querySelector('#startup-feedback')!.getAttribute('nonce')).toBe('__CSP_NONCE_VALUE__')
    expect(html.querySelector('#startup-loading')!.textContent).toContain('Loading')
    expect(html.querySelector('#startup-loading')!.textContent).toContain('正在加载')
    const styles = html.querySelector('#initial-theme-canvas')!.textContent!
    expect(styles).toContain('.dark .startup-shell')
    expect(styles).toContain('prefers-reduced-motion')
    expect((document.querySelector('#startup-error') as HTMLElement).hidden).toBe(true)
  })

  it('keeps the ModuRelay entry point and icon with the standalone web app manifest', () => {
    const html = new DOMParser().parseFromString(source, 'text/html')
    expect(html.title).toBe('ModuRelay AI Gateway')
    expect(html.querySelector('link[rel="icon"]')?.getAttribute('href')).toBe('/modurelay-mark.svg')
    expect(html.querySelector('script[type="module"]')?.getAttribute('src')).toBe('/src/main.ts')
    const manifest = html.querySelector('link[rel="manifest"]')?.getAttribute('href')
    expect(manifest).toBe('/manifest.webmanifest')
    expect(JSON.parse(readFileSync(resolve(testRoot, '../../../public/manifest.webmanifest'), 'utf8')))
      .toMatchObject({ scope: '/', display: 'standalone' })
  })

  it('offers an operable reload after startup fails', () => {
    window.dispatchEvent(new Event('modurelay:startup-error'))
    expect((document.querySelector('#startup-error') as HTMLElement).hidden).toBe(false)
    expect((document.querySelector('#startup-loading') as HTMLElement).hidden).toBe(true)
    expect((document.querySelector('#startup-track') as HTMLElement).hidden).toBe(true)
    const retry = document.querySelector<HTMLButtonElement>('#startup-retry')!
    expect(retry.hidden).toBe(false)
    retry.click()
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('handles entry module errors without treating optional image failures as startup failures', () => {
    document.querySelector('img')!.dispatchEvent(new Event('error'))
    expect((document.querySelector('#startup-error') as HTMLElement).hidden).toBe(true)
    document.querySelector('script[type="module"]')!.dispatchEvent(new Event('error'))
    expect((document.querySelector('#startup-error') as HTMLElement).hidden).toBe(false)
  })

  it('removes startup listeners once the route has mounted', () => {
    window.dispatchEvent(new Event('modurelay:ready'))
    window.dispatchEvent(new Event('modurelay:startup-error'))
    document.querySelector('script[type="module"]')!.dispatchEvent(new Event('error'))
    window.dispatchEvent(new ErrorEvent('error', { message: 'unrelated later error' }))
    expect((document.querySelector('#startup-error') as HTMLElement).hidden).toBe(true)
    document.querySelector<HTMLButtonElement>('#startup-retry')!.click()
    expect(reload).not.toHaveBeenCalled()
  })

  it('also reports module evaluation errors that occur before bootstrap can run', () => {
    window.dispatchEvent(new ErrorEvent('error', { message: 'entry module failed' }))
    expect((document.querySelector('#startup-error') as HTMLElement).hidden).toBe(false)
    expect((document.querySelector('#startup-retry') as HTMLElement).hidden).toBe(false)
  })
})

describe('public-route startup scheduling', () => {
  it('overlaps page download with locale loading but mounts only after localization and route guards', async () => {
    let finishLocale!: () => void
    let finishNavigation!: () => void
    const locale = new Promise<void>((resolve) => { finishLocale = resolve })
    const navigation = new Promise<void>((resolve) => { finishNavigation = resolve })
    const app = { use: vi.fn(), mount: vi.fn() }
    const preload = vi.fn()
    const initVitePreloadErrorRecovery = vi.fn()
    const dispatch = vi.fn()
    const router = { isReady: () => navigation }
    const bootstrap = main.match(/async function bootstrap\(\) \{[\s\S]*?\n\}/u)![0]
    const ready = runInNewContext(bootstrap + '\nbootstrap()', {
      initThemeClass: vi.fn(), initIOSViewportZoomFix: vi.fn(), initVitePreloadErrorRecovery,
      createApp: () => app, App: {}, createPinia: vi.fn(),
      useAppStore: () => ({ initFromInjectedConfig: vi.fn() }),
      brand: {}, updateFavicon: vi.fn(), initI18n: () => locale,
      preloadInitialPublicRoute: preload, router, i18n: {},
      installHomeRouteGuard: vi.fn(),
      window: { location: { pathname: '/login' }, dispatchEvent: dispatch }, Event
    }) as Promise<void>
    expect(initVitePreloadErrorRecovery).toHaveBeenCalledOnce()
    expect(preload).toHaveBeenCalledWith('/login')
    expect(app.use).toHaveBeenCalledTimes(1)
    expect(app.mount).not.toHaveBeenCalled()
    finishLocale()
    await flushPromises()
    expect(app.use).toHaveBeenCalledWith(router)
    expect(app.mount).not.toHaveBeenCalled()
    finishNavigation()
    await ready
    expect(app.mount).toHaveBeenCalledWith('#app')
    expect(dispatch.mock.calls[0][0].type).toBe('modurelay:ready')
  })
})
