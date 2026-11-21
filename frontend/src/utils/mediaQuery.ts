/** A matched query remains optional: unsupported environments keep static content. */
export function getReducedMotionQuery(): MediaQueryList | null {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)')
    : null
}

/** Older WebKit exposes addListener instead of the EventTarget interface. */
export function listenToMediaQuery(media: MediaQueryList | null, listener: () => void): () => void {
  if (typeof media?.addEventListener === 'function') {
    media.addEventListener('change', listener)
    return () => media.removeEventListener('change', listener)
  }
  if (typeof media?.addListener === 'function') {
    media.addListener(listener)
    return () => media.removeListener(listener)
  }
  return () => {}
}
