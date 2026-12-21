import { useEffect, useRef, useState } from 'react'

/** A ref for the end of a list: while on, load runs whenever that end
 * comes near the screen (issue #240). Pass on as "has more, is not
 * loading and the last load did not fail": the watch starts again after
 * each load, so an end still in view loads the next page too, and would ask
 * for a page that fails without end (issue #248). Without IntersectionObserver nothing
 * happens and the list's own button stays the way to load. */
export function useAutoLoad<T extends Element>(on: boolean, load: () => void): (node: T | null) => void {
  const [node, setNode] = useState<T | null>(null)
  const latest = useRef(load)
  useEffect(() => {
    latest.current = load
  })
  useEffect(() => {
    if (!on || !node || typeof IntersectionObserver === 'undefined') return
    const watch = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) latest.current()
    }, { rootMargin: '0px 0px 600px 0px' })
    watch.observe(node)
    return () => watch.disconnect()
  }, [on, node])
  return setNode
}
