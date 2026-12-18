import { AlertTriangle, ShieldAlert, X } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { Button } from './Button'
import { CopyButton } from './CopyButton'
import { ErrorState } from './Feedback'
import { cx } from './cx'

const FOCUSABLE = 'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])'

/** Focus-trapping dialog. Bottom sheet below sm, centered card above. Esc closes when dismissible. */
export function Modal({ title, description, onClose, children, dismissible = true, icon }: {
  title: string; description?: string; onClose: () => void; children: ReactNode; dismissible?: boolean; icon?: ReactNode
}) {
  const ref = useRef<HTMLDivElement>(null)
  const id = useId()
  const closeRef = useRef(onClose)
  useEffect(() => {
    closeRef.current = onClose
  })
  useEffect(() => {
    const prev = document.activeElement as HTMLElement | null
    const el = ref.current!
    const first = el.querySelector<HTMLElement>('[data-autofocus]') ?? el.querySelector<HTMLElement>(FOCUSABLE) ?? el
    first.focus()
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && dismissible) { e.stopPropagation(); closeRef.current() }
      if (e.key !== 'Tab') return
      const f = Array.from(el.querySelectorAll<HTMLElement>(FOCUSABLE))
      if (!f.length) { e.preventDefault(); return }
      const a = document.activeElement
      if (e.shiftKey && (a === f[0] || a === el)) { e.preventDefault(); f[f.length - 1].focus() }
      else if (!e.shiftKey && a === f[f.length - 1]) { e.preventDefault(); f[0].focus() }
    }
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = overflow
      prev?.focus?.()
    }
  }, [dismissible])
  return (
    <div className="anim-fade fixed inset-0 z-50 flex items-end justify-center bg-black/55 sm:items-center sm:p-4" onMouseDown={(e) => e.target === e.currentTarget && dismissible && onClose()}>
      <div
        ref={ref}
        tabIndex={-1}
        role="dialog"
        aria-modal="true"
        aria-labelledby={`${id}-t`}
        aria-describedby={description ? `${id}-d` : undefined}
        className="anim-sheet max-h-[92dvh] w-full overflow-y-auto rounded-t-2xl border border-border bg-surface p-5 shadow-lg outline-none sm:max-w-lg sm:rounded-xl"
      >
        <div className="mb-4 flex items-start gap-3">
          {icon}
          <div className="min-w-0 flex-1">
            <h2 id={`${id}-t`} className="text-base font-semibold text-fg">{title}</h2>
            {description && <p id={`${id}-d`} className="mt-1 text-sm text-muted">{description}</p>}
          </div>
          {dismissible && (
            <button onClick={onClose} aria-label="Close" className="-m-2 grid size-10 place-items-center rounded-md text-subtle hover:bg-surface-2 hover:text-fg"><X className="size-4" /></button>
          )}
        </div>
        {children}
      </div>
    </div>
  )
}

export function ConfirmDialog({ title, message, confirmLabel, busy, error, onConfirm, onCancel }: {
  title: string; message: string; confirmLabel: string; busy?: boolean; error?: string; onConfirm: () => void; onCancel: () => void
}) {
  return (
    <Modal title={title} description={message} onClose={onCancel}
      icon={<div className="grid size-9 shrink-0 place-items-center rounded-full bg-danger-soft text-danger"><AlertTriangle className="size-4" aria-hidden /></div>}>
      {error && <div className="mb-3"><ErrorState message={error} compact /></div>}
      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <Button variant="secondary" onClick={onCancel} data-autofocus>Cancel</Button>
        <Button variant="danger" onClick={onConfirm} loading={busy}>{confirmLabel}</Button>
      </div>
    </Modal>
  )
}

/** One-time secret dialog. The secret lives only in the caller's state and is cleared on close. */
export function SecretDialog({ title, secretLabel, secret, onClose }: { title: string; secretLabel: string; secret: string; onClose: () => void }) {
  return (
    <Modal title={title} onClose={onClose} dismissible={false}
      icon={<div className="grid size-9 shrink-0 place-items-center rounded-full bg-warning-soft text-warning"><ShieldAlert className="size-4" aria-hidden /></div>}>
      <div role="alert" className="rounded-lg border border-warning/40 bg-warning-soft p-3 text-sm text-warning">
        <strong className="font-semibold">Copy the {secretLabel} now.</strong> It is shown only once and cannot be retrieved later.
      </div>
      <div className="mt-4 flex items-stretch gap-2">
        <code className="min-w-0 flex-1 rounded-md border border-border bg-surface-2 p-3 font-mono text-xs break-all select-all">{secret}</code>
        <CopyButton text={secret} iconOnly label="Copy secret" />
      </div>
      <div className="mt-5 flex justify-end">
        <Button onClick={onClose}>I have copied it</Button>
      </div>
    </Modal>
  )
}

export function Tooltip({ text, children }: { text: string; children: ReactNode }) {
  const id = useId()
  return (
    <span className="group relative inline-flex" aria-describedby={id}>
      {children}
      <span id={id} role="tooltip" className="pointer-events-none absolute bottom-full left-1/2 z-40 mb-1.5 -translate-x-1/2 rounded-md bg-fg px-2 py-1 text-xs whitespace-nowrap text-bg opacity-0 shadow-md transition-opacity duration-150 group-focus-within:opacity-100 group-hover:opacity-100">
        {text}
      </span>
    </span>
  )
}

export type MenuItem = { label: string; icon?: ReactNode; onSelect: () => void; danger?: boolean }

/** Accessible dropdown menu: Esc / outside click closes, arrow keys move. */
export function Menu({ label, trigger, items, align = 'right', header }: { label: string; trigger: ReactNode; items: MenuItem[]; align?: 'left' | 'right'; header?: ReactNode }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const id = useId()
  useEffect(() => {
    if (!open) return
    root.current?.querySelector<HTMLElement>('[role=menuitem]')?.focus()
    const down = (e: MouseEvent) => !root.current?.contains(e.target as Node) && setOpen(false)
    document.addEventListener('mousedown', down)
    return () => document.removeEventListener('mousedown', down)
  }, [open])
  function key(e: React.KeyboardEvent) {
    if (e.key === 'Escape') { setOpen(false); root.current?.querySelector<HTMLElement>('button')?.focus(); return }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const f = Array.from(root.current!.querySelectorAll<HTMLElement>('[role=menuitem]'))
    const i = f.indexOf(document.activeElement as HTMLElement)
    f[(i + (e.key === 'ArrowDown' ? 1 : -1) + f.length) % f.length]?.focus()
  }
  return (
    <div ref={root} className="relative" onKeyDown={key}>
      <button type="button" aria-label={label} aria-haspopup="menu" aria-expanded={open} aria-controls={open ? id : undefined} onClick={() => setOpen(!open)}
        className="inline-flex min-h-10 items-center gap-2 rounded-md px-2 text-muted hover:bg-surface-2 hover:text-fg sm:min-h-9">
        {trigger}
      </button>
      {open && (
        <div id={id} role="menu" aria-label={label} className={cx('anim-fade absolute z-40 mt-1 min-w-48 rounded-lg border border-border bg-surface p-1 shadow-lg', align === 'right' ? 'right-0' : 'left-0')}>
          {header}
          {items.map((i) => (
            <button key={i.label} role="menuitem" type="button" onClick={() => { setOpen(false); i.onSelect() }}
              className={cx('flex min-h-10 w-full items-center gap-2 rounded-md px-2.5 text-left text-sm hover:bg-surface-2 focus:bg-surface-2 focus:outline-none', i.danger ? 'text-danger' : 'text-fg')}>
              {i.icon}{i.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
