import { onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'

export type HomeCatalogStatus = 'idle' | 'loading' | 'ready' | 'unavailable'

/** A page-local, viewport-gated read: never shares personalized catalog data. */
export function useHomeModelCatalog(
  root: Ref<HTMLElement | null>,
  enabled: Readonly<Ref<boolean>>,
  canRead: Readonly<Ref<boolean>>,
  identity?: Readonly<Ref<string | number>>,
  secondaryRoot?: Readonly<Ref<HTMLElement | null>>
) {
  const catalog = ref<ModelPlazaResponse | null>(null)
  const status = ref<HomeCatalogStatus>('idle')
  let mounted = false
  let generation = 0
  let approached = false
  let observer: IntersectionObserver | null = null
  let controller: AbortController | null = null
  let pending: Promise<void> | null = null

  function targets() {
    return [...new Set([root.value, secondaryRoot?.value].filter((element): element is HTMLElement => !!element))]
  }

  function clear() {
    generation++
    observer?.disconnect()
    observer = null
    controller?.abort()
    controller = null
    pending = null
    approached = false
    catalog.value = null
    status.value = 'idle'
  }

  async function reload(): Promise<void> {
    if (!mounted || !enabled.value || !canRead.value || !targets().length || !approached) return
    if (pending) return pending
    const currentGeneration = generation
    const element = root.value
    const secondaryElement = secondaryRoot?.value
    const requestController = new AbortController()
    controller = requestController
    catalog.value = null
    status.value = 'loading'
    const isCurrent = () => mounted && generation === currentGeneration &&
      enabled.value && canRead.value && root.value === element && secondaryRoot?.value === secondaryElement &&
      !requestController.signal.aborted

    pending = Promise.resolve().then(async () => {
      if (!isCurrent()) return
      const data = await getModelPlaza({ signal: requestController.signal })
      if (!isCurrent()) return
      catalog.value = data
      status.value = 'ready'
    }).catch(() => {
      if (!isCurrent()) return
      catalog.value = null
      status.value = 'unavailable'
    }).finally(() => {
      if (generation === currentGeneration) {
        controller = null
        pending = null
      }
    })
    return pending
  }

  function sync(retainApproach = false) {
    const wasApproached = retainApproach && approached
    clear()
    if (!mounted || !enabled.value || !targets().length) return
    if (!canRead.value) {
      status.value = 'unavailable'
      return
    }
    if (wasApproached) {
      approached = true
      void reload()
      return
    }
    if (typeof IntersectionObserver === 'undefined') {
      approached = true
      void reload()
      return
    }
    const currentGeneration = generation
    const element = root.value
    const secondaryElement = secondaryRoot?.value
    observer = new IntersectionObserver(entries => {
      if (!mounted || generation !== currentGeneration || !enabled.value || !canRead.value ||
        root.value !== element || secondaryRoot?.value !== secondaryElement || approached ||
        !entries.some(entry => entry.isIntersecting)) return
      approached = true
      observer?.disconnect()
      observer = null
      void reload()
    }, { rootMargin: '360px 0px', threshold: 0.01 })
    targets().forEach(target => observer?.observe(target))
  }

  // Synchronous invalidation also catches revoke/restore transitions in one tick.
  watch([root, enabled, canRead, () => secondaryRoot?.value], () => sync(), { flush: 'sync' })
  if (identity) watch(identity, () => sync(true), { flush: 'sync' })
  onMounted(() => {
    mounted = true
    sync()
  })
  onBeforeUnmount(() => {
    mounted = false
    clear()
  })

  return { catalog, status, reload }
}
