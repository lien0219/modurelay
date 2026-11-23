import { onScopeDispose, watch } from 'vue'

interface ThemeRoute {
  name?: string | symbol | null
  path: string
  meta: { requiresAuth?: unknown }
  params?: { id?: unknown }
  query?: { embedded?: unknown }
  customMenuItems?: readonly { id: string; url?: string; page_slug?: string }[]
}

/** Presentation boundary only: never used to grant access to a route. */
export function isConsoleThemeRoute(route: ThemeRoute): boolean {
  // The official public catalog shares the console's data controls, including
  // body-mounted Select menus. Both plaza layouts use this visual scope;
  // authentication still decides the layout and access in the existing guards.
  const officialPlaza = route.name === 'ModelPlaza' || route.path === '/model-plaza'
  if (route.meta.requiresAuth !== true && !officialPlaza) return false
  if (/^\/custom(?:\/|$)/i.test(route.path)) {
    const id = route.params?.id
    if (typeof id !== 'string' || !id) return false
    const item = route.customMenuItems?.find((menuItem) => menuItem.id === id)
    if (!item || item.page_slug) return false
    return item.url?.startsWith('http://') === true || item.url?.startsWith('https://') === true
  }
  // Independent authored, canvas, Station, and portal surfaces retain their skin.
  return !/^\/(?:canvas|station|portal)(?:\/|$)/i.test(route.path)
}

/** Apply before route children render so body-mounted controls inherit the host theme. */
export function useConsoleThemeScope(getRoute: () => ThemeRoute) {
  const stop = watch(
    () => isConsoleThemeRoute(getRoute()),
    (enabled) => {
      if (typeof document !== 'undefined') {
        document.documentElement.classList.toggle('mr-console-theme', enabled)
      }
    },
    { immediate: true, flush: 'sync' },
  )

  onScopeDispose(() => {
    stop()
    if (typeof document !== 'undefined') document.documentElement.classList.remove('mr-console-theme')
  })
}
