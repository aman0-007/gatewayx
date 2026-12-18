import { useId, useRef, useState, type KeyboardEvent } from 'react'
import { CopyButton } from './CopyButton'
import { cx } from './cx'

export type CodeVariant = { label: string; code: string }

/**
 * Mono code panel with a copy button. Pass several variants (e.g. curl and JavaScript)
 * to get an ARIA tab list; pass one for a plain block. `title` labels a single block.
 */
export function CodeBlock({ variants, title, className, copyLabel = 'Copy' }: { variants: CodeVariant[]; title?: string; className?: string; copyLabel?: string }) {
  const [i, setI] = useState(0)
  const id = useId()
  const list = useRef<HTMLDivElement>(null)
  const cur = variants[Math.min(i, variants.length - 1)]
  const tabs = variants.length > 1

  function key(e: KeyboardEvent) {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return
    const n = (i + (e.key === 'ArrowRight' ? 1 : -1) + variants.length) % variants.length
    setI(n)
    requestAnimationFrame(() => list.current?.querySelectorAll<HTMLElement>('[role=tab]')[n]?.focus())
  }

  return (
    <div className={cx('overflow-hidden rounded-md border border-border bg-surface', className)}>
      <div className="flex min-h-11 items-center justify-between gap-2 border-b border-border pr-1.5 pl-3">
        {tabs ? (
          <div ref={list} role="tablist" aria-label="Code language" onKeyDown={key} className="flex gap-4 self-stretch">
            {variants.map((v, n) => (
              <button key={v.label} role="tab" type="button" id={`${id}-t${n}`} aria-selected={n === i} aria-controls={`${id}-p`} tabIndex={n === i ? 0 : -1}
                onClick={() => setI(n)}
                className={cx('relative font-mono text-xs transition-colors duration-150',
                  n === i ? 'text-fg after:absolute after:inset-x-0 after:bottom-0 after:h-0.5 after:bg-accent' : 'text-muted hover:text-fg')}>
                {v.label}
              </button>
            ))}
          </div>
        ) : (
          <span className="font-mono text-xs text-muted">{title ?? cur.label}</span>
        )}
        <CopyButton text={cur.code} label={copyLabel} variant="ghost" />
      </div>
      <pre id={`${id}-p`} role={tabs ? 'tabpanel' : undefined} aria-labelledby={tabs ? `${id}-t${i}` : undefined} tabIndex={0}
        className="overflow-x-auto p-4 font-mono text-[12.5px] leading-relaxed text-fg">
        <code>{cur.code}</code>
      </pre>
    </div>
  )
}
