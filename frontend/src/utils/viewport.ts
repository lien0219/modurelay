export interface VisibleViewport {
  left: number
  top: number
  right: number
  bottom: number
  width: number
  height: number
}

/** Fixed portals use layout coordinates; keyboard/zoom bounds may cover less. */
export function getVisibleViewport(): VisibleViewport {
  const viewport = window.visualViewport
  const left = viewport?.offsetLeft ?? 0
  const top = viewport?.offsetTop ?? 0
  const width = viewport?.width ?? window.innerWidth
  const height = viewport?.height ?? window.innerHeight
  return { left, top, width, height, right: left + width, bottom: top + height }
}
