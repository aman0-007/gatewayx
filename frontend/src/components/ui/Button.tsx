import { Loader2 } from 'lucide-react'
import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { cx } from './cx'

const variants = {
  primary: 'bg-accent text-accent-fg hover:bg-accent-hover shadow-sm',
  secondary: 'bg-surface text-fg border border-border-strong hover:bg-surface-2 shadow-sm',
  ghost: 'text-muted hover:bg-surface-2 hover:text-fg',
  danger: 'bg-danger text-white hover:opacity-90 shadow-sm dark:text-[#12151c]',
}

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: keyof typeof variants
  loading?: boolean
  icon?: ReactNode
  size?: 'md' | 'sm' | 'icon'
}

export function Button({ variant = 'primary', size = 'md', loading, icon, className, children, disabled, ...p }: ButtonProps) {
  return (
    <button
      type="button"
      {...p}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={cx(
        'inline-flex shrink-0 items-center justify-center gap-2 rounded-md font-medium whitespace-nowrap transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-55',
        size === 'md' && 'min-h-10 px-3.5 text-sm',
        size === 'sm' && 'min-h-10 px-3 text-sm sm:min-h-8 sm:px-2.5 sm:text-xs',
        size === 'icon' && 'size-10 sm:size-9',
        variants[variant],
        className,
      )}
    >
      {loading ? <Loader2 className="size-4 animate-spin" aria-hidden /> : icon}
      {children}
    </button>
  )
}
