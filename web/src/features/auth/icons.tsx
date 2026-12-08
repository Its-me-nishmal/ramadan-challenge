import type { SVGProps } from 'react'

/** Staff-only glyphs missing from @/ui Icon (same 24px stroke style). */
const P = {
  copy: 'M9 9h10v11H9zM5 15V4h10',
  dots: 'M12 6h.01M12 12h.01M12 18h.01',
  user: 'M12 12a4 4 0 100-8 4 4 0 000 8zM4.5 20a7.5 7.5 0 0115 0',
  logout: 'M10 4H5v16h5M15 8l4 4-4 4M19 12H9',
  phone: 'M5 4h4l2 5-2.5 1.5a11 11 0 005 5L15 13l5 2v4a1 1 0 01-1 1A15 15 0 014 5a1 1 0 011-1z',
  chevron: 'M6 9l6 6 6-6',
  list: 'M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01',
  chart: 'M4 20V10M10 20V4M16 20v-8M22 20H2',
} as const
export type GlyphName = keyof typeof P
export function Glyph({ name, size = 20, ...rest }: { name: GlyphName; size?: number } & Omit<SVGProps<SVGSVGElement>, 'name'>) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false" {...rest}>
      <path d={P[name]} />
    </svg>
  )
}
