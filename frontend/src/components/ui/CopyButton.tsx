import { Check, Copy } from 'lucide-react'
import { useState } from 'react'
import { Button } from './Button'

export function CopyButton({ text, label = 'Copy', iconOnly }: { text: string; label?: string; iconOnly?: boolean }) {
  const [state, setState] = useState<'idle' | 'ok' | 'fail'>('idle')
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setState('ok')
    } catch {
      setState('fail')
    }
    setTimeout(() => setState('idle'), 2000)
  }
  const text2 = state === 'ok' ? 'Copied' : state === 'fail' ? 'Copy failed' : label
  return (
    <Button variant="secondary" size={iconOnly ? 'icon' : 'sm'} onClick={copy} aria-label={iconOnly ? `${label}` : undefined} title={iconOnly ? text2 : undefined}
      icon={state === 'ok' ? <Check className="size-3.5 text-success" aria-hidden /> : <Copy className="size-3.5" aria-hidden />}>
      {iconOnly ? <span className="sr-only" aria-live="polite">{state === 'ok' ? 'Copied' : ''}</span> : text2}
    </Button>
  )
}
