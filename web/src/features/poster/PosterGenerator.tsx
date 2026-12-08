import { useEffect, useMemo, useRef, useState } from 'react'
import { toPng } from 'html-to-image'
import QRCode from 'qrcode'
import { Button, Field, Icon, Input, Tabs, TabsContent, TabsList, TabsTrigger, toast } from '@/ui'
import { useI18n } from '@/lib/i18n'

type Lang = 'ml' | 'en'

type Tpl = 'story' | 'square' | 'a4'
const SIZES: Record<Tpl, { w: number; h: number }> = { story: { w: 1080, h: 1920 }, square: { w: 1080, h: 1080 }, a4: { w: 1240, h: 1754 } }

export interface PosterProps { name: string; link: string; titleMl: string; titleEn: string; qr: string; tpl: Tpl; scanMl: string; scanEn: string; byMl: string; byEn: string; lang?: Lang }

/** Pure presentational poster at fixed pixel size (scaled in preview by the caller). Inline styles only so html-to-image is reliable offline. */
export function Poster({ name, link, titleMl, titleEn, qr, tpl, scanMl, scanEn, byMl, byEn, lang = 'ml' }: PosterProps) {
  const { w, h } = SIZES[tpl]
  const k = w / 1080
  const font = "'Noto Sans Malayalam Variable','Inter Variable',system-ui,sans-serif"
  const tall = tpl !== 'square'
  const primaryTitle = lang === 'en' ? titleEn : titleMl
  const secondaryTitle = lang === 'en' ? titleMl : titleEn
  const primaryScan = lang === 'en' ? scanEn : scanMl
  const secondaryScan = lang === 'en' ? scanMl : scanEn
  const byLabel = lang === 'en' ? `${byEn} · ${byMl}` : `${byMl} · ${byEn}`
  return (
    <div style={{ width: w, height: h, position: 'relative', overflow: 'hidden', fontFamily: font, color: '#14161a', background: '#ffffff', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'space-between', padding: `${(tall ? 120 : 76) * k}px ${80 * k}px`, boxSizing: 'border-box', textAlign: 'center' }}>
      <div style={{ position: 'absolute', inset: 0, backgroundImage: "url(\"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='56' height='56' viewBox='0 0 56 56' fill='none' stroke='%230a8f62' stroke-opacity='0.16' stroke-width='1'%3E%3Crect x='11' y='11' width='34' height='34'/%3E%3Crect x='11' y='11' width='34' height='34' transform='rotate%2845 28 28%29'/%3E%3Ccircle cx='28' cy='28' r='6'/%3E%3Cpath d='M0 28h11M45 28h11M28 0v11M28 45v11'/%3E%3C/svg%3E\")", backgroundSize: `${78 * k}px`, backgroundPosition: 'center' }} />
      <div style={{ position: 'absolute', inset: 0, background: 'linear-gradient(#ffffff00 0%, #ffffff 22%, #ffffff 78%, #ffffff00 100%)' }} />
      <div style={{ position: 'relative' }}>
        <div style={{ fontSize: 34 * k, letterSpacing: 6 * k, color: '#0d8a5e', fontWeight: 600 }}>RAMADAN CHALLENGE</div>
        <div style={{ fontSize: (tall ? 88 : 76) * k, fontWeight: 700, lineHeight: 1.35, marginTop: 36 * k, letterSpacing: -1 * k }}>{primaryTitle}</div>
        <div style={{ fontSize: 42 * k, fontWeight: 500, color: '#6b6e75', marginTop: 14 * k, lineHeight: 1.3 }}>{secondaryTitle}</div>
      </div>
      <div style={{ position: 'relative', background: '#fff', borderRadius: 44 * k, padding: 36 * k, border: `${2 * k}px solid #e8e8e6` }}>
        {qr ? <img src={qr} width={(tpl === 'square' ? 420 : 560) * k} height={(tpl === 'square' ? 420 : 560) * k} alt="" style={{ display: 'block' }} /> : <div style={{ width: (tpl === 'square' ? 420 : 560) * k, height: (tpl === 'square' ? 420 : 560) * k }} />}
      </div>
      <div style={{ position: 'relative' }}>
        <div style={{ fontSize: 52 * k, fontWeight: 700, lineHeight: 1.4 }}>{primaryScan}</div>
        <div style={{ fontSize: 36 * k, color: '#6b6e75' }}>{secondaryScan}</div>
        {name && <div style={{ marginTop: 28 * k, fontSize: 42 * k, fontWeight: 600, color: '#0d8a5e' }}>{byLabel}: {name}</div>}
        <div style={{ marginTop: 14 * k, fontSize: 28 * k, color: '#8a8d93', wordBreak: 'break-all' }}>{link.replace(/^https?:\/\//, '')}</div>
      </div>
    </div>
  )
}

export function PosterGenerator({ defaultName = '', defaultLink = '', defaultTitleMl = 'റമദാൻ ചലഞ്ച്: ഈത്തപ്പഴ പായ്ക്ക് വാങ്ങൂ', defaultTitleEn = 'Ramadan Challenge: buy a dates pack' }: { defaultName?: string; defaultLink?: string; defaultTitleMl?: string; defaultTitleEn?: string }) {
  const { t, lang } = useI18n()
  const [tpl, setTpl] = useState<Tpl>('story')
  const [name, setName] = useState(defaultName)
  const [link, setLink] = useState(defaultLink || (typeof location !== 'undefined' ? location.origin : ''))
  const [titleMl, setTitleMl] = useState(defaultTitleMl)
  const [titleEn, setTitleEn] = useState(defaultTitleEn)
  const [qr, setQr] = useState('')
  const [busy, setBusy] = useState(false)
  const node = useRef<HTMLDivElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const [scale, setScale] = useState(0.3)

  useEffect(() => { let off = false; QRCode.toDataURL(link || ' ', { margin: 1, width: 640, errorCorrectionLevel: 'M', color: { dark: '#14161a', light: '#ffffff' } }).then((u) => { if (!off) setQr(u) }); return () => { off = true } }, [link])
  const { w, h } = SIZES[tpl]
  useEffect(() => {
    const el = box.current; if (!el) return
    const fit = () => setScale(Math.min(el.clientWidth / w, 440 / h))
    fit(); const ro = new ResizeObserver(fit); ro.observe(el); return () => ro.disconnect()
  }, [w, h])

  const props = useMemo<PosterProps>(() => ({ name, link, titleMl, titleEn, qr, tpl, scanMl: 'പായ്ക്ക് വാങ്ങാൻ സ്കാൻ ചെയ്യൂ', scanEn: 'Scan to buy a pack', byMl: 'പങ്കിടുന്നത്', byEn: 'Shared by', lang }), [name, link, titleMl, titleEn, qr, tpl, lang])

  async function render(): Promise<Blob> {
    if (!node.current) throw new Error('no node')
    await document.fonts?.ready
    const url = await toPng(node.current, { width: w, height: h, pixelRatio: 1, cacheBust: false, style: { transform: 'none' } })
    return await (await fetch(url)).blob()
  }
  async function download() {
    setBusy(true)
    try { const b = await render(); const a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = `ramadan-poster-${tpl}.png`; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 3000) }
    catch { toast({ title: t('common.error'), tone: 'danger' }) } finally { setBusy(false) }
  }
  async function share() {
    setBusy(true)
    try {
      const b = await render()
      const file = new File([b], `ramadan-poster-${tpl}.png`, { type: 'image/png' })
      if (navigator.canShare?.({ files: [file] })) await navigator.share({ files: [file], title: t('poster.share_title'), text: link })
      else { const a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = file.name; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 3000) }
    } catch { /* cancelled */ } finally { setBusy(false) }
  }

  const canShare = typeof navigator !== 'undefined' && typeof navigator.share === 'function'
  const mlLangLabel = lang === 'ml' ? 'മലയാളം' : 'Malayalam'
  const enLangLabel = lang === 'ml' ? 'ഇംഗ്ലീഷ്' : 'English'

  return (
    <div className="safe-b space-y-3 pt-2">
      <Tabs value={tpl} onValueChange={(v) => setTpl(v as Tpl)}>
        <TabsList aria-label={t('poster.template')}>
          <TabsTrigger value="story">{t('poster.t.story')}</TabsTrigger><TabsTrigger value="square">{t('poster.t.square')}</TabsTrigger><TabsTrigger value="a4">{t('poster.t.a4')}</TabsTrigger>
        </TabsList>
        <TabsContent value={tpl} />
      </Tabs>
      <Field label={t('poster.name')}>{(a) => <Input id={a.id} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
      <div ref={box} className="w-full">
        <div className="mx-auto overflow-hidden rounded-lg border border-border" style={{ width: w * scale, height: h * scale }}>
          <div style={{ width: w, height: h, transform: `scale(${scale})`, transformOrigin: 'top left' }}>
            <div ref={node} style={{ width: w, height: h }}><Poster {...props} /></div>
          </div>
        </div>
      </div>
      <details className="group rounded-lg border border-border bg-surface">
        <summary className="flex min-h-11 cursor-pointer items-center justify-between px-4 text-sm font-medium text-muted">{t('poster.more')}<Icon name="chevron" size={16} className="chev transition-transform" /></summary>
        <div className="grid gap-3 px-4 pb-3">
          <Field label={t('poster.link')}>{(a) => <Input id={a.id} type="url" inputMode="url" value={link} onChange={(e) => setLink(e.target.value)} />}</Field>
          <Field label={`${t('poster.campaign')} (${mlLangLabel})`}>{(a) => <Input id={a.id} value={titleMl} onChange={(e) => setTitleMl(e.target.value)} />}</Field>
          <Field label={`${t('poster.campaign')} (${enLangLabel})`}>{(a) => <Input id={a.id} value={titleEn} onChange={(e) => setTitleEn(e.target.value)} />}</Field>
        </div>
      </details>
      <div className="flex gap-3">
        <Button size="lg" className="flex-1" loading={busy} onClick={download}><Icon name="download" size={18} />{t('common.download')}</Button>
        {canShare && <Button variant="secondary" size="lg" loading={busy} onClick={share} aria-label={t('common.share')}><Icon name="share" size={18} />{t('common.share')}</Button>}
      </div>
    </div>
  )
}
