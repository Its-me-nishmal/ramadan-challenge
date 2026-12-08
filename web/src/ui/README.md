# web/src/ui (shared design system)

Import from `@/ui`. All colours/radii/type come from CSS variables in `src/styles/tokens.css`; use Tailwind utilities `bg-surface text-fg text-muted border-border bg-primary text-primary-fg bg-accent text-accent-fg bg-success-soft text-success ... rounded-md rounded-lg shadow-card shadow-pop`.
Animation: pure CSS springs (`linear()` easing vars `--spring-*` and `.a-pop/.a-badge/.a-bar/.a-fill/.a-odo/.a-rank/.a-tick` classes in `styles/index.css`; `usePresence` for exit). The motion library is no longer in the app graph (MotionProvider kept but unmounted). Reduced motion is honoured by the global media query.

| Export | Props / notes |
|---|---|
| `cn(...classes)` | join truthy class strings |
| `Icon` | `name` (check x plus minus package share download pin shield receipt sun moon globe wifioff refresh users clock calendar qr home alert sparkle trophy), `size?` |
| `Button` | `variant` primary/accent/secondary/ghost/danger, `size` md/lg/icon, `loading` (min height 48 px) |
| `Badge` | `tone` neutral/primary/accent/success/warn/danger. Add text or icon, never colour alone |
| `Skeleton` | `className` sets size |
| `Card` | padded rounded surface |
| `Sheet` | `open onOpenChange title description? footer? closeLabel?` bottom drawer (Radix Dialog) |
| `Dialog` | `open onOpenChange title description? closeLabel?` |
| `toast({title, description?, tone?, icon?, duration?})` + `<Toaster/>` | imperative; Toaster mounted in root layout |
| `Tabs TabsList TabsTrigger TabsContent` | Radix Tabs, styled (48 px triggers) |
| `ProgressRing` | `value max size? stroke? label` children render in centre |
| `Odometer` | `value` (integer, e.g. rupees) `prefix? label className` rolling digits, size via font-size |
| `LiveAnnounce` | `text ms?` sr-only polite region throttled (10 s) |
| `Field` | render-prop `{id, describedBy, invalid}` + `label hint? error?`; use with `Input` / `Select` |
| `Input Select Switch Stepper` | 48 px controls; Stepper `value onChange min max label decLabel incLabel` |

Other shared modules: `@/lib/i18n` (`I18nProvider`, `useI18n` -> `t t2 pick lang setLang`; add keys to `src/i18n/en.ts` AND `ml.ts`), `@/lib/theme`, `@/lib/format` (`rupees`, `groupIN`, `timeAgo`, `newIdemKey`), `@/lib/api` (`apiRequest(path,{method,body,token,idem})`, `ApiError`), `@/lib/sse` (`useSSE`, `connectSSE`).
Utility classes: `.num` tabular numerals, `.flash` row highlight (add class when a row changes, remove after ~1.2 s), `.sr-only`, `.safe-b`.
