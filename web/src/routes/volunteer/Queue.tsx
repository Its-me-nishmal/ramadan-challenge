import { useState } from 'react'
import { Badge, Button, Icon, Sheet } from '@/ui'
import { useI18n } from '@/lib/i18n'
import { rupees } from '@/lib/format'
import { Empty } from '@/features/auth/ui'
import { useCashQueue } from '@/features/offline/useCashQueue'
import type { ItemState } from '@/features/offline/queue'

const TONE: Record<ItemState, 'neutral' | 'warn' | 'success' | 'danger'> = { queued: 'warn', syncing: 'neutral', synced: 'success', failed: 'danger' }

/** Small "N pending" pill; opens the offline cash queue as a sheet. Hidden when nothing was saved on this phone. */
export function QueuePill() {
  const { t } = useI18n()
  const q = useCashQueue()
  const [open, setOpen] = useState(false)
  if (q.items.length === 0) return null
  return (
    <>
      <button type="button" onClick={() => setOpen(true)} role="status"
        className={`inline-flex min-h-10 items-center gap-1.5 rounded-full px-3 text-xs font-semibold ${q.pending > 0 ? 'bg-warn-soft text-warn' : 'bg-surface-2 text-muted'}`}>
        <Icon name={q.pending > 0 ? 'refresh' : 'check'} size={14} />{q.pending > 0 ? t('st.pending_n', { n: q.pending }) : t('st.sent')}
      </button>
      <Sheet open={open} onOpenChange={setOpen} title={t('st.vol_cash')} closeLabel={t('common.close')}>
        {q.items.length === 0 ? <Empty icon="receipt" text={t('st.cash_empty')} /> : (
          <ul className="divide-y divide-border">
            {q.items.map((i) => (
              <li key={i.key} className="flex items-center justify-between gap-3 py-3">
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium">{i.body.buyer_name} <span className="font-normal text-muted">{i.product_label}</span></p>
                  <p className="num text-xs text-muted">{rupees(i.body.amount_paise)}{i.error && i.state !== 'synced' ? ` · ${i.error}` : ''}</p>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <Badge tone={TONE[i.state]}>{t(`st.state_${i.state}` as 'st.state_queued')}</Badge>
                  {i.state === 'failed' && <Button variant="ghost" size="icon" className="!min-h-11 !min-w-11" aria-label={t('common.retry')} onClick={() => void q.retry(i.key)}><Icon name="refresh" size={18} /></Button>}
                  {(i.state === 'failed' || i.state === 'queued') && <Button variant="ghost" size="icon" className="!min-h-11 !min-w-11" aria-label={t('st.remove')} onClick={() => void q.remove(i.key)}><Icon name="x" size={18} /></Button>}
                </div>
              </li>
            ))}
          </ul>
        )}
      </Sheet>
    </>
  )
}
