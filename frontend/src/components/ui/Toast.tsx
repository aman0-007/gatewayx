import { CheckCircle2, Info, X, XCircle } from 'lucide-react'
import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { Ctx, type ToastItem as T } from './toastCtx'


const icon = { success: CheckCircle2, error: XCircle, info: Info }
const color = { success: 'text-success', error: 'text-danger', info: 'text-info' }
let seq = 0

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<T[]>([])
  const dismiss = (id: number) => setItems((l) => l.filter((t) => t.id !== id))
  const toast = useCallback((text: string, kind: T['kind'] = 'success') => {
    const id = ++seq
    setItems((l) => [...l.slice(-3), { id, kind, text }])
    setTimeout(() => setItems((l) => l.filter((t) => t.id !== id)), 4500)
  }, [])
  const value = useMemo(() => ({ toast }), [toast])
  return (
    <Ctx.Provider value={value}>
      {children}
      <div role="status" aria-live="polite" className="pointer-events-none fixed inset-x-3 bottom-3 z-[70] flex flex-col items-end gap-2 sm:inset-x-auto sm:right-4 sm:bottom-4">
        {items.map((t) => {
          const I = icon[t.kind]
          return (
            <div key={t.id} className="anim-sheet pointer-events-auto flex w-full max-w-sm items-start gap-3 rounded-md border border-border bg-surface p-3 text-sm text-fg shadow-lg">
              <I className={`mt-0.5 size-4 shrink-0 ${color[t.kind]}`} strokeWidth={1.5} aria-hidden />
              <span className="min-w-0 flex-1 break-words">{t.text}</span>
              <button onClick={() => dismiss(t.id)} aria-label="Dismiss" className="-m-2 grid size-10 place-items-center rounded text-muted hover:text-fg"><X className="size-4" strokeWidth={1.5} /></button>
            </div>
          )
        })}
      </div>
    </Ctx.Provider>
  )
}
