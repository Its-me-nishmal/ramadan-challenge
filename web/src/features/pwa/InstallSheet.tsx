import { Button, Icon, Sheet } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { getDeferredPrompt } from './pwa'

export default function InstallSheet({ kind, onClose }: { kind: 'android' | 'ios'; onClose: () => void }) {
  const { t } = useI18n()
  const install = async () => {
    const ev = getDeferredPrompt()
    onClose()
    if (ev) { await ev.prompt(); await ev.userChoice.catch(() => null) }
  }
  return (
    <Sheet open onOpenChange={(o) => { if (!o) onClose() }} title={kind === 'ios' ? t('pwa.ios_title') : t('pwa.install')} closeLabel={t('pwa.later')}
      footer={kind === 'android' ? <Button size="lg" className="w-full" onClick={() => void install()}><Icon name="download" size={18} />{t('pwa.add')}</Button> : <Button size="lg" variant="secondary" className="w-full" onClick={onClose}>{t('pwa.later')}</Button>}>
      <div className="flex items-center gap-4 pb-2 pt-2">
        <img src="/icons/icon-192.png" alt="" width={56} height={56} className="size-14 shrink-0 rounded-[14px]" />
        {kind === 'ios' ? (
          <p className="flex flex-wrap items-center gap-x-1.5 text-[0.9375rem] leading-relaxed">{t('pwa.ios_tap')}<span className="inline-grid size-8 place-items-center rounded-md bg-surface-2 text-primary"><Icon name="share" size={18} /></span>{t('pwa.ios_add')}</p>
        ) : <p className="text-[0.9375rem]">{t('app.name')}</p>}
      </div>
    </Sheet>
  )
}
