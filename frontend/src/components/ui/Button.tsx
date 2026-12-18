import { Loader2 } from 'lucide-react'
import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { buttonClass, type ButtonVariant } from './styles'

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant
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
      className={buttonClass(variant, size, className)}
    >
      {loading ? <Loader2 className="size-4 animate-spin" strokeWidth={1.5} aria-hidden /> : icon}
      {children}
    </button>
  )
}
