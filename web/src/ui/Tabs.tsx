import * as T from '@radix-ui/react-tabs'
import type { ComponentProps } from 'react'
import { cn } from './cn'
export const Tabs = T.Root
export function TabsList({ className, ...p }: ComponentProps<typeof T.List>) {
  return <T.List className={cn('flex gap-1 overflow-x-auto rounded-full bg-surface-2 p-1', className)} {...p} />
}
export function TabsTrigger({ className, ...p }: ComponentProps<typeof T.Trigger>) {
  return <T.Trigger className={cn('min-h-11 flex-1 whitespace-nowrap rounded-full px-4 text-sm font-medium text-muted transition-[background,color] data-[state=active]:bg-primary-soft data-[state=active]:text-primary', className)} {...p} />
}
export const TabsContent = T.Content
