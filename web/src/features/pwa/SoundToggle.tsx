import { useSyncExternalStore } from 'react'
import { setSound, soundEnabled, subscribeSound } from '@/lib/sound'
import { useI18n } from '@/lib/i18n'

/** Footer mute/unmute for UI sounds. */
export function SoundToggle() {
  const { t } = useI18n()
  const on = useSyncExternalStore(subscribeSound, soundEnabled, () => true)
  return (
    <button type="button" role="switch" aria-checked={on} onClick={() => setSound(!on)} className="inline-flex min-h-11 items-center gap-1.5 px-3 underline-offset-2 hover:underline">
      <span aria-hidden="true">{on ? '🔊' : '🔇'}</span>{on ? t('snd.on') : t('snd.off')}
    </button>
  )
}
