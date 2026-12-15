import { useLayoutEffect, useId, useRef, useState } from 'react'
import type { ReactNode } from 'react'

/** Présente les critères de la bibliothèque sans dupliquer leur état dans le panneau. */
export function LibraryFilters({ count, children }: { count: number; children: ReactNode }) {
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)

  /** Ancre le panneau au bouton et borne sa surface au viewport disponible. */
  function position() {
    if (!trigger.current || !panel.current) return
    const rect = trigger.current.getBoundingClientRect()
    const viewportWidth = document.documentElement.clientWidth
    if (rect.bottom <= 0 || rect.top >= innerHeight || rect.right <= 0 || rect.left >= viewportWidth) {
      if (panel.current.matches(':popover-open')) {
        const focusInside = panel.current.contains(document.activeElement)
        panel.current.hidePopover()
        if (focusInside) document.getElementById('main')?.focus({ preventScroll: true })
      }
      return
    }

    const width = Math.min(340, viewportWidth - 32)
    let anchor = rect.bottom
    // Sur mobile, dégager les critères actifs si le panneau reste assez haut pour les commandes.
    const summary = viewportWidth <= 520 ? document.querySelector('.library-summary')?.getBoundingClientRect() : undefined
    if (summary && innerHeight - summary.bottom >= 176) anchor = Math.max(anchor, summary.bottom)
    const top = Math.max(8, Math.min(anchor + 8, innerHeight - 80))
    panel.current.style.width = width + 'px'
    panel.current.style.left = Math.max(16, Math.min(rect.right - width, viewportWidth - width - 16)) + 'px'
    panel.current.style.top = top + 'px'
    panel.current.style.maxHeight = Math.max(0, innerHeight - top - 16) + 'px'
  }

  useLayoutEffect(() => {
    if (open) position()
  })

  useLayoutEffect(() => {
    if (!open) return
    function reposition(event: Event) {
      // Le défilement des suggestions ne déplace pas le panneau qui les contient.
      if (event.type === 'scroll' && event.target instanceof Node && panel.current?.contains(event.target)) return
      position()
    }
    window.addEventListener('resize', reposition)
    window.addEventListener('scroll', reposition, true)
    return () => {
      window.removeEventListener('resize', reposition)
      window.removeEventListener('scroll', reposition, true)
    }
  }, [open])

  return <>
    <button ref={trigger} className="button library-filter-trigger" popoverTarget={id}
      aria-expanded={open} aria-controls={id} onClick={position}>
      Filtres{count > 0 && <span className="filter-count">{count}</span>}
    </button>
    <div ref={panel} id={id} popover="auto" className="library-filter" role="region"
      aria-label="Filtrage de la bibliothèque"
      onToggle={event => {
        const visible = event.newState === 'open'
        setOpen(visible)
        if (visible) {
          position()
          panel.current?.querySelector('input')?.focus({ preventScroll: true })
        }
      }}>
      {children}
    </div>
  </>
}
