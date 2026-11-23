import { effectScope, reactive } from 'vue'
import { afterEach, describe, expect, it } from 'vitest'
import { isConsoleThemeRoute, useConsoleThemeScope } from '../useConsoleThemeScope'

afterEach(() => {
  document.documentElement.className = ''
})

describe('official console theme boundary', () => {
  it.each(['/dashboard', '/keys', '/usage', '/profile', '/purchase', '/admin/users'])('includes %s without deciding authorization', (path) => {
    expect(isConsoleThemeRoute({ path, meta: { requiresAuth: true } })).toBe(true)
    expect(isConsoleThemeRoute({ path, meta: { requiresAuth: false } })).toBe(false)
  })

  it.each(['/home', '/login', '/register', '/key-usage'])('keeps public %s outside the console scope', (path) => {
    expect(isConsoleThemeRoute({ path, meta: {} })).toBe(false)
  })

  it.each(['/custom/example', '/canvas', '/canvas/editor', '/canvas/video', '/station', '/portal/example'])('preserves the independent skin of %s', (path) => {
    expect(isConsoleThemeRoute({ path, meta: { requiresAuth: true } })).toBe(false)
  })

  it('applies the console theme to a configured custom iframe host', () => {
    expect(isConsoleThemeRoute({
      path: '/custom/docs',
      params: { id: 'docs' },
      meta: { requiresAuth: true },
      customMenuItems: [{ id: 'docs', url: 'https://docs.example.com' }],
    })).toBe(true)
  })

  it('keeps Markdown custom pages outside the console theme', () => {
    expect(isConsoleThemeRoute({
      path: '/custom/docs',
      params: { id: 'docs' },
      meta: { requiresAuth: true },
      customMenuItems: [{ id: 'docs', url: 'md:guide' }],
    })).toBe(false)
  })

  it('updates the scope when public settings resolve a custom iframe target', () => {
    const route = reactive({
      path: '/custom/docs',
      params: { id: 'docs' },
      meta: { requiresAuth: true },
      customMenuItems: [] as { id: string; url: string; page_slug?: string }[],
    })
    const scope = effectScope()
    scope.run(() => useConsoleThemeScope(() => route))

    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)
    route.customMenuItems.push({ id: 'docs', url: 'https://docs.example.com' })
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)
    route.customMenuItems[0].url = 'md:guide'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)

    scope.stop()
  })

  it('themes the official catalog and its body-mounted controls in both layouts', () => {
    const route = { path: '/model-plaza', meta: { requiresAuth: false }, query: { embedded: '1' } }
    expect(isConsoleThemeRoute(route)).toBe(true)
    expect(isConsoleThemeRoute({ ...route, query: {} })).toBe(true)
    expect(isConsoleThemeRoute({ ...route, query: { embedded: ['1'] } })).toBe(true)
    expect(isConsoleThemeRoute({ ...route, path: '/home' })).toBe(false)
  })

  it.each(['/model-plaza/', '/MODEL-PLAZA', '/MODEL-PLAZA/'])('uses the resolved plaza identity for %s', (path) => {
    const route = { name: 'ModelPlaza', path, meta: { requiresAuth: false }, query: { embedded: '1' } }
    expect(isConsoleThemeRoute(route)).toBe(true)
    expect(isConsoleThemeRoute({ ...route, query: {} })).toBe(true)
  })

  it.each(['/CANVAS', '/Canvas/editor', '/CUSTOM/example', '/STATION', '/PORTAL/example'])('preserves independent %s with case-insensitive route matching', (path) => {
    expect(isConsoleThemeRoute({ path, meta: { requiresAuth: true } })).toBe(false)
  })

  it('retains the catalog theme across layout switches and relinquishes it on public navigation', () => {
    const route = reactive({ path: '/model-plaza', meta: { requiresAuth: false }, query: { embedded: '1' } })
    const scope = effectScope()
    scope.run(() => useConsoleThemeScope(() => route))
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)
    route.query.embedded = '0'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)
    route.query.embedded = '1'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)
    route.path = '/home'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)
    route.path = '/model-plaza'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)
    route.path = '/login'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)
    scope.stop()
  })

  it('synchronously updates the document for portals and removes only its own class on teardown', () => {
    const route = reactive({ path: '/dashboard', meta: { requiresAuth: true } })
    document.documentElement.className = 'dark unrelated-class'
    const scope = effectScope()
    scope.run(() => useConsoleThemeScope(() => route))
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)

    route.path = '/custom/authored-html'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)
    route.path = '/admin/usage'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(true)
    route.meta.requiresAuth = false
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)
    route.meta.requiresAuth = true
    scope.stop()

    expect(document.documentElement.className).toBe('dark unrelated-class')
    route.path = '/keys'
    expect(document.documentElement.classList.contains('mr-console-theme')).toBe(false)
  })
})
