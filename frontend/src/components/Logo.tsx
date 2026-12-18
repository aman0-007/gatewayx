import { cx } from './ui'

/**
 * GateWayX mark: a lintel on two posts (the gate), with an X across the opening.
 * Ink parts use currentColor; the X uses the accent token. Legible at 16px.
 */
export function LogoMark({ size = 24, className, title }: { size?: number; className?: string; title?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} role={title ? 'img' : undefined} aria-label={title} aria-hidden={title ? undefined : true}>
      <rect x="1.5" y="2.5" width="21" height="3" fill="currentColor" />
      <rect x="3.5" y="5.5" width="3" height="16" fill="currentColor" />
      <rect x="17.5" y="5.5" width="3" height="16" fill="currentColor" />
      <path d="M8.75 9.25 15.25 18.75M15.25 9.25 8.75 18.75" stroke="var(--accent, #D6471F)" strokeWidth="2.25" strokeLinecap="square" />
    </svg>
  )
}

export default function Logo({ variant = 'full', size = 24, className }: { variant?: 'mark' | 'full'; size?: number; className?: string }) {
  if (variant === 'mark') return <LogoMark size={size} className={className} title="GateWayX" />
  return (
    <span className={cx('inline-flex items-center gap-2 text-fg', className)}>
      <LogoMark size={size} />
      <span className="font-display leading-none font-semibold tracking-[-0.01em]" style={{ fontSize: Math.round(size * 0.78) }}>
        GateWay<span className="text-accent">X</span>
      </span>
    </span>
  )
}
