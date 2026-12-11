import { useEffect, useRef, useState } from 'react'
import { Button, Icon, Sheet, toast } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { haptic } from '@/lib/haptic'
import type { OrderView } from '@/lib/types'
import { CARD_H, CARD_W, OrderShareCard } from './OrderShareCard'

/** Preview + share the order as a designed image (WhatsApp via the system share sheet; download + wa.me fallback on desktop). */
export function OrderShareSheet({ order, open, onOpenChange }: { order: OrderView; open: boolean; onOpenChange: (o: boolean) => void }) {
  const { t, lang } = useI18n()
  const [qr, setQr] = useState('')
  const [busy, setBusy] = useState<'' | 'share' | 'save'>('')
  const [scale, setScale] = useState(0.3)
  const node = useRef<HTMLDivElement>(null)
  const [box, setBox] = useState<HTMLDivElement | null>(null)
  const link = `${location.origin}/c/${order.campaign_slug ?? ''}`.replace(/\/c\/$/, '')
  const text = `${t('ord.share_text')}\n${link}`

  useEffect(() => {
    if (!open || qr) return
    let off = false
    void import('qrcode').then((m) => m.default.toDataURL(link, { margin: 1, width: 400, errorCorrectionLevel: 'M', color: { dark: '#04261f', light: '#ffffff' } })).then((u) => { if (!off) setQr(u) }).catch(() => {})
    return () => { off = true }
  }, [open, qr, link])
  useEffect(() => {
    if (!box) return
    const fit = () => setScale(Math.min(box.clientWidth / CARD_W, 460 / CARD_H))
    fit(); const ro = new ResizeObserver(fit); ro.observe(box); return () => ro.disconnect()
  }, [box, open])

  async function render(): Promise<Blob> {
    if (!node.current) throw new Error('no node')
    const { toPng } = await import('html-to-image')
    await document.fonts?.ready
    const opts = { width: CARD_W, height: CARD_H, pixelRatio: 1, cacheBust: false, style: { transform: 'none' } }
    await toPng(node.current, opts) // first pass warms background images/fonts
    return await (await fetch(await toPng(node.current, opts))).blob()
  }
  const save = (b: Blob, name: string) => { const a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(a.href), 3000) }

  async function share() {
    setBusy('share'); haptic.light()
    try {
      const b = await render()
      const file = new File([b], 'ramadan-challenge-order.png', { type: 'image/png' })
      if (navigator.canShare?.({ files: [file] })) await navigator.share({ files: [file], title: t('app.name'), text })
      else { save(b, file.name); window.open(`https://wa.me/?text=${encodeURIComponent(text)}`, '_blank', 'noopener'); toast({ title: t('img.saved'), icon: 'check' }) }
    } catch (e) { if (!(e instanceof DOMException && e.name === 'AbortError')) toast({ title: t('common.error'), tone: 'danger' }) }
    finally { setBusy('') }
  }
  async function download() {
    setBusy('save')
    try { save(await render(), 'ramadan-challenge-order.png'); toast({ title: t('img.saved'), icon: 'check' }) }
    catch { toast({ title: t('common.error'), tone: 'danger' }) } finally { setBusy('') }
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange} title={t('img.title')} closeLabel={t('common.close')}
      footer={(
        <div className="space-y-2">
          <Button size="lg" className="w-full shadow-card" loading={busy === 'share'} disabled={!!busy || !qr} onClick={() => void share()}><Icon name="share" size={20} />{t('img.wa')}</Button>
          <Button variant="ghost" className="w-full text-muted" loading={busy === 'save'} disabled={!!busy || !qr} onClick={() => void download()}><Icon name="download" size={18} />{t('img.dl')}</Button>
        </div>
      )}>
      <div ref={setBox} className="w-full pb-2">
        <div className="a-pop mx-auto overflow-hidden rounded-2xl shadow-pop" style={{ width: CARD_W * scale, height: CARD_H * scale }}>
          <div style={{ width: CARD_W, height: CARD_H, transform: `scale(${scale})`, transformOrigin: 'top left' }}>
            <div ref={node} style={{ width: CARD_W, height: CARD_H }}><OrderShareCard order={order} qr={qr} link={link} lang={lang} /></div>
          </div>
        </div>
      </div>
    </Sheet>
  )
}
