import { onScopeDispose, watch } from 'vue'

interface ThemeRoute {
  name?: string | symbol | null
  path: string
  meta: { requiresAuth?: unknown }
  query?: { embedded?: unknown }
}

/** Presentation boundary only: never used to grant access to a route. */
export function isConsoleThemeRoute(route: ThemeRoute): boolean {
  // The official public catalog shares the console's data controls, including
  // body-mounted Select menus. Both plaza layouts use this visual scope;
  // authentication still decides the layout and access in the existing guards.
  const officialPlaza = route.name === 'ModelPlaza' || route.path === '/model-plaza'
  if (route.meta.requiresAuth !== true && !officialPlaza) return false
  // Authored HTML and the independent canvas application retain their skin.
  return !/^\/(?:custom|canvas|station|portal)(?:\/|$)/i.test(route.path)
}

/** Apply before route children render so portals and Canvas charts inherit
 * the same theme. Other public/custom routes relinquish the scope. */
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
