import { useRef, type HTMLAttributes, type KeyboardEvent, type ReactNode, type TdHTMLAttributes, type ThHTMLAttributes } from 'react'
import { cx } from './cx'

export function Card({ className, ...p }: HTMLAttributes<HTMLDivElement>) {
  return <div {...p} className={cx('rounded-md border border-border bg-surface', className)} />
}

export function CardHeader({ title, subtitle, actions }: { title: string; subtitle?: string; actions?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3">
      <div className="min-w-0">
        <h2 className="text-sm font-semibold text-fg">{title}</h2>
        {subtitle && <p className="text-xs text-muted">{subtitle}</p>}
      </div>
      {actions}
    </div>
  )
}

/** Scrolls horizontally inside its own box so the page never does. */
export function Table({ children, caption }: { children: ReactNode; caption?: string }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        {caption && <caption className="sr-only">{caption}</caption>}
        {children}
      </table>
    </div>
  )
}
export const Th = ({ className, ...p }: ThHTMLAttributes<HTMLTableCellElement>) => (
  <th scope="col" {...p} className={cx('border-b border-border px-4 py-2.5 font-mono text-[11px] font-medium tracking-wider text-muted uppercase', className)} />
)
export const Td = ({ className, ...p }: TdHTMLAttributes<HTMLTableCellElement>) => (
  <td {...p} className={cx('border-b border-border px-4 py-3 align-middle', className)} />
)

/** Segmented control (e.g. time range). Arrow keys move between options. */
export function Tabs<T extends string | number>({ value, onChange, items, label }: { value: T; onChange: (v: T) => void; items: { value: T; label: string }[]; label: string }) {
  const ref = useRef<HTMLDivElement>(null)
  function key(e: KeyboardEvent) {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
    const i = items.findIndex((x) => x.value === value)
    const n = items[(i + (e.key === 'ArrowRight' ? 1 : -1) + items.length) % items.length]
    onChange(n.value)
    requestAnimationFrame(() => ref.current?.querySelector<HTMLElement>('[aria-selected=true]')?.focus())
  }
  return (
    <div ref={ref} role="tablist" aria-label={label} onKeyDown={key} className="inline-flex rounded-md border border-border bg-surface p-0.5">
      {items.map((i) => (
        <button
          key={String(i.value)}
          role="tab"
          type="button"
          aria-selected={i.value === value}
          tabIndex={i.value === value ? 0 : -1}
          onClick={() => onChange(i.value)}
          className={cx(
            'min-h-10 rounded px-3 text-sm font-medium transition-colors duration-150 sm:min-h-8',
            i.value === value ? 'bg-primary text-primary-fg' : 'text-muted hover:text-fg',
          )}
        >
          {i.label}
        </button>
      ))}
    </div>
  )
}

/** Underlined tab bar for navigation tabs (each item renders its own link or button). */
export function TabBar({ label, children }: { label: string; children: ReactNode }) {
  return (
    <nav aria-label={label} className="-mx-4 overflow-x-auto border-b border-border px-4 sm:mx-0 sm:px-0">
      <div className="flex gap-5">{children}</div>
    </nav>
  )
}
/** Stat figure with a mono label and tabular numbers. */
export function Stat({ label, value, hint, tone }: { label: string; value: ReactNode; hint?: ReactNode; tone?: 'danger' | 'warning' | 'success' }) {
  return (
    <div className="rounded-md border border-border bg-surface px-4 py-3.5">
      <p className="font-mono text-[11px] tracking-wider text-muted uppercase">{label}</p>
      <p className={cx('num mt-1.5 text-2xl font-medium text-fg', tone === 'danger' && 'text-danger', tone === 'warning' && 'text-warning', tone === 'success' && 'text-success')}>{value}</p>
      {hint && <p className="mt-0.5 text-xs text-muted">{hint}</p>}
    </div>
  )
}
