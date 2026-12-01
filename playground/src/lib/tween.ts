import { useEffect, useRef, useState } from 'react'

const still = matchMedia('(prefers-reduced-motion: reduce)')

export function useTween(value: number, ms = 900): number {
  const [shown, setShown] = useState(still.matches ? value : 0)
  const from = useRef(shown)
  useEffect(() => {
    if (still.matches) {
      from.current = value
      setShown(value)
      return
    }
    const start = performance.now()
    const a = from.current
    let frame = 0
    const step = (now: number) => {
      const p = Math.min(1, (now - start) / ms)
      const v = a + (value - a) * (1 - Math.pow(1 - p, 3))
      from.current = v
      setShown(v)
      if (p < 1) frame = requestAnimationFrame(step)
    }
    frame = requestAnimationFrame(step)
    return () => cancelAnimationFrame(frame)
  }, [value, ms])
  return shown
}
