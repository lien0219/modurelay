export function observeHeaderHeight(header: HTMLElement, layout: HTMLElement): () => void {
  const updateHeight = () => {
    layout.style.setProperty('--console-header-height', `${header.getBoundingClientRect().height}px`)
  }

  updateHeight()

  const observer = typeof ResizeObserver === 'undefined'
    ? undefined
    : new ResizeObserver(updateHeight)

  observer?.observe(header)
  window.addEventListener('resize', updateHeight)

  return () => {
    observer?.disconnect()
    window.removeEventListener('resize', updateHeight)
    layout.style.removeProperty('--console-header-height')
  }
}
