import { onScopeDispose, watch } from 'vue'

interface ThemeRoute {
  name?: string | symbol | null
  path: string
  meta: { requiresAuth?: unknown }
  query?: { embedded?: unknown }
}

/** Presentation boundary only: never used to grant access to a route. */
export function isConsoleThemeRoute(route: ThemeRoute, authenticated = false): boolean {
  // Match ModelPlazaView's existing presentation choice: an anonymous or
  // standalone plaza retains its own skin, while the signed-in embedded
  // version renders AppLayout and must keep the console theme.
  const embeddedPlaza = (route.name === 'ModelPlaza' || route.path === '/model-plaza') &&
    route.query?.embedded === '1' && authenticated
  if (route.meta.requiresAuth !== true && !embeddedPlaza) return false
  // Authored HTML and the independent canvas application retain their skin.
  return !/^\/(?:custom|canvas|station|portal)(?:\/|$)/i.test(route.path)
}

/** Apply before route children render so portals and Canvas charts inherit
 * the same theme. Public/custom routes immediately relinquish the scope. */
export function useConsoleThemeScope(getRoute: () => ThemeRoute, getAuthenticated: () => boolean = () => false) {
  const stop = watch(
    () => isConsoleThemeRoute(getRoute(), getAuthenticated()),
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
