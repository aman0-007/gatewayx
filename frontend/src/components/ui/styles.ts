import { cx } from './cx'

/** Primary is ink-filled (paper-filled in dark). The accent is never a button fill. */
const variants = {
  primary: 'bg-primary text-primary-fg hover:bg-primary-hover border border-primary',
  secondary: 'bg-transparent text-fg border border-border-strong hover:bg-surface-2',
  ghost: 'text-muted border border-transparent hover:bg-surface-2 hover:text-fg',
  danger: 'bg-danger text-danger-fg border border-danger hover:opacity-90',
}

export type ButtonVariant = keyof typeof variants

export function buttonClass(variant: ButtonVariant = 'primary', size: 'md' | 'sm' | 'icon' = 'md', className?: string) {
  return cx(
    'inline-flex shrink-0 items-center justify-center gap-2 rounded-md font-medium whitespace-nowrap transition-colors duration-150 disabled:cursor-not-allowed disabled:opacity-55',
    size === 'md' && 'min-h-10 px-4 text-sm',
    size === 'sm' && 'min-h-10 px-3 text-sm sm:min-h-8 sm:px-2.5 sm:text-[13px]',
    size === 'icon' && 'size-10 sm:size-9',
    variants[variant],
    className,
  )
}

export const tabLinkClass = (active: boolean) =>
  cx('relative inline-flex min-h-10 items-center text-sm font-medium whitespace-nowrap transition-colors duration-150',
    active ? 'text-fg after:absolute after:inset-x-0 after:-bottom-px after:h-0.5 after:bg-accent' : 'text-muted hover:text-fg')

