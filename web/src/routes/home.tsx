import { Link } from '@tanstack/react-router'
import { Button, Icon } from '@/ui'
import { MyOrderLink } from '@/features/buyer/LiveBits'
import { useI18n } from '@/lib/i18n'
export default function Home() {
  const { t } = useI18n()
  const slug = (import.meta.env.VITE_DEFAULT_SLUG as string | undefined) ?? 'demo'
  return (
    <div className="space-y-5 pt-2">
      <section className="hero-card relative overflow-hidden rounded-xl text-white">
        <div className="relative z-10 flex min-h-[22rem] flex-col justify-end gap-4 p-5">
          <span className="grid size-14 place-items-center rounded-full bg-black/35 text-white backdrop-blur-md"><Icon name="crescent" size={28} /></span>
          <h1 className="text-3xl font-extrabold leading-tight drop-shadow-lg">{t('home.title')}</h1>
        </div>
      </section>
      <div className="flex flex-col gap-3">
        <Link to="/c/$slug" params={{ slug }}><Button size="lg" className="w-full shadow-card">{t('home.open_demo')}</Button></Link>
        <Link to="/poster"><Button variant="secondary" size="lg" className="w-full">{t('home.poster')}</Button></Link>
      </div>
      <div className="relative isolate pb-6 pt-10"><div className="skyline-fade" aria-hidden="true" /><MyOrderLink /></div>
    </div>
  )
}
