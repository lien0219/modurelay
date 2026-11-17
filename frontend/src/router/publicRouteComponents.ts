// Share the importers with the router so a direct public-page visit can fetch
// its view while the selected locale loads, without running route setup early.
export const publicRouteComponents = {
  '/home': () => import('@/views/HomeView.vue'),
  '/login': () => import('@/views/auth/LoginView.vue'),
  '/register': () => import('@/views/auth/RegisterView.vue')
} as const

export function preloadInitialPublicRoute(path: string): void {
  const normalized = path.replace(/\/+$/u, '') || '/home'
  if (!Object.prototype.hasOwnProperty.call(publicRouteComponents, normalized)) return
  const load = publicRouteComponents[normalized as keyof typeof publicRouteComponents]
  // Navigation still owns errors, redirects and retries. This speculative
  // request must never turn a recoverable preload failure into a startup error.
  void load().catch(() => {})
}
