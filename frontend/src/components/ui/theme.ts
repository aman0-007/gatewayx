import { useCallback, useEffect, useState } from 'react'

/** Only the theme choice is persisted ('light' | 'dark'); with no choice, follow the OS. */
export function useTheme() {
  const [dark, setDark] = useState(() => document.documentElement.classList.contains('dark'))
  useEffect(() => {
    const mq = matchMedia('(prefers-color-scheme: dark)')
    const on = () => {
      if (localStorage.getItem('theme')) return
      document.documentElement.classList.toggle('dark', mq.matches)
      setDark(mq.matches)
    }
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  const toggle = useCallback(() => {
    const next = !document.documentElement.classList.contains('dark')
    document.documentElement.classList.toggle('dark', next)
    localStorage.setItem('theme', next ? 'dark' : 'light')
    setDark(next)
  }, [])
  return { dark, toggle }
}
