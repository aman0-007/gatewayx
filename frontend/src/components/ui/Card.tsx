import type { HTMLAttributes, ReactNode, TdHTMLAttributes, ThHTMLAttributes } from 'react'
import { cx } from './cx'

export function Card({ className, ...p }: HTMLAttributes<HTMLDivElement>) {
  return <div {...p} className={cx('rounded-lg border border-border bg-surface shadow-sm', className)} />
}

export function CardHeader({ title, subtitle, actions }: { title: string; subtitle?: string; actions?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-3">
      <div className="min-w-0">
        <h2 className="text-sm font-semibold text-fg">{title}</h2>
        {subtitle && <p className="text-xs text-subtle">{subtitle}</p>}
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
  <th scope="col" {...p} className={cx('border-b border-border bg-surface-2/60 px-4 py-2.5 text-xs font-medium tracking-wide text-subtle uppercase', className)} />
)
export const Td = ({ className, ...p }: TdHTMLAttributes<HTMLTableCellElement>) => (
  <td {...p} className={cx('border-b border-border px-4 py-3 align-middle', className)} />
)

export function Tabs<T extends string | number>({ value, onChange, items, label }: { value: T; onChange: (v: T) => void; items: { value: T; label: string }[]; label: string }) {
  return (
    <div role="tablist" aria-label={label} className="inline-flex rounded-lg border border-border bg-surface-2 p-0.5">
      {items.map((i) => (
        <button
          key={String(i.value)}
          role="tab"
          type="button"
          aria-selected={i.value === value}
          onClick={() => onChange(i.value)}
          className={cx(
            'min-h-10 rounded-md px-3 text-sm font-medium transition-colors duration-150 sm:min-h-8',
            i.value === value ? 'bg-surface text-fg shadow-sm' : 'text-muted hover:text-fg',
          )}
        >
          {i.label}
        </button>
      ))}
    </div>
  )
}
