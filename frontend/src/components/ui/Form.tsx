import { useId, type InputHTMLAttributes, type ReactNode, type SelectHTMLAttributes } from 'react'
import { ChevronDown } from 'lucide-react'
import { cx } from './cx'

const control =
  'block min-h-10 w-full rounded-md border bg-surface px-3 text-sm text-fg transition-colors duration-150 placeholder:text-muted/80 focus:border-fg focus:outline-none focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accent disabled:opacity-60'

type FieldProps = { label: string; hint?: ReactNode; error?: string; children: (p: { id: string; 'aria-describedby'?: string; invalid: boolean }) => ReactNode }

/** Label + control + helper/error text, wired with htmlFor / aria-describedby. */
export function Field({ label, hint, error, children }: FieldProps) {
  const id = useId()
  const descId = `${id}-d`
  const msg = error ?? hint
  return (
    <div>
      <label htmlFor={id} className="mb-1.5 block text-sm font-medium text-fg">{label}</label>
      {children({ id, 'aria-describedby': msg ? descId : undefined, invalid: !!error })}
      {msg && (
        <p id={descId} className={cx('mt-1.5 text-xs', error ? 'text-danger' : 'text-muted')} role={error ? 'alert' : undefined}>
          {msg}
        </p>
      )}
    </div>
  )
}

export function Input({ invalid, mono, className, ...p }: InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean; mono?: boolean }) {
  return (
    <input
      {...p}
      aria-invalid={invalid || undefined}
      className={cx(control, invalid ? 'border-danger' : 'border-border-strong', mono && 'font-mono text-[13px]', className)}
    />
  )
}

export function Select({ invalid, className, children, ...p }: SelectHTMLAttributes<HTMLSelectElement> & { invalid?: boolean }) {
  return (
    <div className="relative">
      <select {...p} aria-invalid={invalid || undefined} className={cx(control, 'appearance-none pr-9', invalid ? 'border-danger' : 'border-border-strong', className)}>
        {children}
      </select>
      <ChevronDown className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted" strokeWidth={1.5} aria-hidden />
    </div>
  )
}

export function Switch({ checked, onChange, label, disabled }: { checked: boolean; onChange: (v: boolean) => void; label: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cx(
        'relative inline-flex h-6 w-11 shrink-0 items-center rounded-full border transition-colors duration-150 disabled:opacity-55',
        checked ? 'border-primary bg-primary' : 'border-border-strong bg-surface-2',
      )}
    >
      <span className={cx('inline-block size-4.5 rounded-full transition-transform duration-150', checked ? 'translate-x-5.5 bg-primary-fg' : 'translate-x-0.5 bg-border-strong')} />
    </button>
  )
}
