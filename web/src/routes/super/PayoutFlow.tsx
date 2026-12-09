import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Field, Input, Select, Sheet, toast } from '@/ui'
import { ErrorBox, ListSkeleton, fp } from '@/features/auth/ui'
import { authed } from '@/lib/authed-api'
import { useI18n } from '@/lib/i18n'
import { rupees } from '@/lib/format'

/** Payout in two steps inside a sheet: 1 preview breakdown, 2 UTR then confirm. */
export function PayoutFlow() {
  const { t, pick } = useI18n()
  const qc = useQueryClient()
  const camps = useQuery({ queryKey: ['super-campaigns'], queryFn: authed.super.campaigns })
  const [cid, setCid] = useState('')
  const [utr, setUtr] = useState('')
  const [confirm, setConfirm] = useState(false)
  const [open, setOpen] = useState(false)
  const [step, setStep] = useState<1 | 2>(1)
  const camp = camps.data?.find((c) => c.id === cid)
  const preview = useMutation({
    mutationFn: () => authed.super.payoutPreview(camp!.mahal_id, camp!.id),
    onSuccess: () => { setStep(1); setConfirm(false); setOpen(true) },
    onError: (e) => toast({ title: e instanceof Error ? e.message : t('common.error'), tone: 'danger', icon: 'alert' }),
  })
  const create = useMutation({
    mutationFn: () => authed.super.createPayout({ mahal_id: camp!.mahal_id, campaign_id: camp!.id, utr: utr.trim(), order_ids: preview.data!.order_ids }),
    onSuccess: () => { toast({ title: t('st.payout_created'), tone: 'success', icon: 'check' }); setOpen(false); preview.reset(); setUtr(''); setConfirm(false); void qc.invalidateQueries({ queryKey: ['super-audit'] }) },
    onError: (e) => toast({ title: e instanceof Error ? e.message : t('common.error'), tone: 'danger', icon: 'alert' }),
  })
  if (camps.isLoading) return <ListSkeleton rows={2} />
  if (camps.error) return <ErrorBox error={camps.error} onRetry={() => void camps.refetch()} />
  const p = preview.data
  const rows = p ? ([['st.payout_orders_n', String(p.order_ids.length)], ['st.gross', rupees(p.gross_paise)], ['st.fee', `- ${rupees(p.our_fee_paise)}`], ['st.cash_netted', `- ${rupees(p.cash_net_paise)}`]] as const) : []
  return (
    <div className="mx-auto max-w-sm space-y-3">
      <Field label={t('st.campaign')}>{(f) => (
        <Select {...fp(f)} value={cid} onChange={(e) => setCid(e.target.value)}>
          <option value="">{t('st.select')}</option>
          {camps.data?.map((c) => <option key={c.id} value={c.id}>{pick(c.title_ml, c.title_en)} ({c.mahal_id})</option>)}
        </Select>)}</Field>
      <Button className="w-full" disabled={!camp} loading={preview.isPending} onClick={() => preview.mutate()}>{t('st.payout_preview')}</Button>

      <Sheet open={open && !!p} onOpenChange={setOpen} title={`${t('st.payout')} ${step}/2`} closeLabel={t('common.close')}>
        {p && (p.order_ids.length === 0 ? <p className="py-6 text-center text-sm text-muted">{t('st.payout_none')}</p> : (
          <div className="space-y-4 pb-4">
            {step === 1 ? (
              <>
                <dl className="divide-y divide-border text-sm">
                  {rows.map(([k, v]) => <div key={k} className="flex justify-between py-2.5"><dt className="text-muted">{t(k)}</dt><dd className="num font-medium">{v}</dd></div>)}
                  <div className="flex justify-between py-3 text-lg font-semibold"><dt>{t('st.net_payout')}</dt><dd className="num">{rupees(p.payout_paise)}</dd></div>
                </dl>
                <Button size="lg" className="w-full" onClick={() => setStep(2)}>{t('st.next')}</Button>
              </>
            ) : (
              <>
                <p className="num text-center text-3xl font-semibold min-[400px]:text-4xl">{rupees(p.payout_paise)}</p>
                <Field label="UTR">{(f) => <Input {...fp(f)} value={utr} onChange={(e) => { setUtr(e.target.value); setConfirm(false) }} maxLength={64} className="num" autoFocus />}</Field>
                {!confirm
                  ? <Button size="lg" className="w-full" disabled={!utr.trim()} onClick={() => setConfirm(true)}>{t('st.payout_create')}</Button>
                  : <Button size="lg" variant="danger" className="w-full" loading={create.isPending} onClick={() => create.mutate()}>{t('st.payout_confirm', { amount: rupees(p.payout_paise) })}</Button>}
                <Button variant="ghost" className="w-full" onClick={() => { setStep(1); setConfirm(false) }}>{t('common.back')}</Button>
              </>
            )}
          </div>
        ))}
      </Sheet>
    </div>
  )
}
