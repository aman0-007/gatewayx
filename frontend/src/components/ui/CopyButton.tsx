import { Check, Copy } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Button } from './Button'

export function CopyButton({ text, label = 'Copy', iconOnly, variant = 'secondary' }: { text: string; label?: string; iconOnly?: boolean; variant?: 'secondary' | 'ghost' }) {
  const [state, setState] = useState<'idle' | 'ok' | 'fail'>('idle')
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setState('ok')
    } catch {
      setState('fail')
    }
    clearTimeout(timer.current)
    timer.current = setTimeout(() => setState('idle'), 2000)
  }
  const shown = state === 'ok' ? 'Copied' : state === 'fail' ? 'Copy failed' : label
  return (
    <Button variant={variant} size={iconOnly ? 'icon' : 'sm'} onClick={copy} aria-label={iconOnly ? label : undefined} title={iconOnly ? shown : undefined}
      icon={state === 'ok' ? <Check className="size-3.5 text-success" strokeWidth={1.5} aria-hidden /> : <Copy className="size-3.5" strokeWidth={1.5} aria-hidden />}>
      {iconOnly ? <span className="sr-only" aria-live="polite">{state === 'ok' ? 'Copied' : ''}</span> : <span aria-live="polite">{shown}</span>}
    </Button>
  )
}
