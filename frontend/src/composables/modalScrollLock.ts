// Each visible overlay owns its lock so a closing sibling cannot unlock it.
const owners = new Set<symbol>()

export function setModalScrollLock(owner: symbol, isOpen: boolean): void {
  if (isOpen) owners.add(owner)
  else owners.delete(owner)
  if (typeof document !== 'undefined') {
    document.body.classList.toggle('modal-open', owners.size > 0)
  }
}
