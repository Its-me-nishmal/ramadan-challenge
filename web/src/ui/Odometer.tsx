
const DIGITS = [0, 1, 2, 3, 4, 5, 6, 7, 8, 9]
function Digit({ d }: { d: number }) {
  return (
    <span className="relative inline-block h-[1.2em] w-[0.62em] overflow-hidden text-center align-bottom" aria-hidden="true">
      <span className="a-odo absolute inset-x-0 top-0 flex flex-col" style={{ transform: `translateY(${-d * 10}%)` }}>
        {DIGITS.map((n) => <span key={n} className="block h-[1.2em] leading-[1.2em]">{n}</span>)}
      </span>
    </span>
  )
}
export interface OdometerProps { value: number; prefix?: string; className?: string; label: string }
/** Odometer-style roll. Digits column per char (Indian grouping), tabular. Layout is stable: fixed digit width. */
export function Odometer({ value, prefix = '', className, label }: OdometerProps) {
  const s = Math.max(0, Math.trunc(value)).toLocaleString('en-IN')
  const chars = s.split('')
  // key digits from the right so a new leading digit does not remount the others
  return (
    <span className={`num inline-flex items-end font-semibold tracking-tight leading-none ${className ?? ''}`} role="img" aria-label={`${prefix}${s} ${label}`}>
      {prefix && <span aria-hidden="true" className="mr-[0.08em] h-[1.2em] leading-[1.2em]">{prefix}</span>}
      {chars.map((ch, i) => {
        const fromRight = chars.length - 1 - i
        return /\d/.test(ch)
          ? <Digit key={`d${fromRight}`} d={Number(ch)} />
          : <span key={`s${fromRight}`} aria-hidden="true" className="inline-block h-[1.2em] w-[0.3em] text-center leading-[1.2em]">{ch}</span>
      })}
    </span>
  )
}
