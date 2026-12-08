import { Card, Icon } from '@/ui'
import { useI18n } from '@/lib/i18n'
export function ComingSoon({ title }: { title: string }) {
  const { t } = useI18n()
  return <Card className="space-y-2 text-center"><Icon name="clock" size={32} className="mx-auto text-primary" /><h1 className="text-xl font-bold">{title}</h1><p className="text-muted">{t('common.coming_soon')}. {t('common.coming_soon_desc')}</p></Card>
}
