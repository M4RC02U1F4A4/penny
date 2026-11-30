import { useEffect, useState } from 'react'

export const PHONE_QUERY = '(max-width: 760px)'

/** True on a phone-width screen (the layout of frames 18–21). */
export function usePhone(): boolean {
  const [phone, setPhone] = useState(() => typeof window !== 'undefined' && window.matchMedia?.(PHONE_QUERY).matches)
  useEffect(() => {
    const m = window.matchMedia?.(PHONE_QUERY)
    if (!m) return
    const on = () => setPhone(m.matches)
    m.addEventListener('change', on)
    return () => m.removeEventListener('change', on)
  }, [])
  return !!phone
}
