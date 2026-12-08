import { LazyMotion, MotionConfig } from 'motion/react'
import type { ReactNode } from 'react'
/** Wrap the app once. Animation features load async (keeps entry bundle small). Use the lightweight `m.*` components (not `motion.*`). */
export function MotionProvider({ children }: { children: ReactNode }) {
  return <LazyMotion features={() => import('./motionFeatures').then((m) => m.default)} strict><MotionConfig reducedMotion="user">{children}</MotionConfig></LazyMotion>
}
