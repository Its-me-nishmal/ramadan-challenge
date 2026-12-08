import { createRootRoute, createRoute, createRouter, lazyRouteComponent, Link } from '@tanstack/react-router'
import { Root } from './app/Root'
import { Card } from '@/ui'

const root = createRootRoute({
  component: Root,
  notFoundComponent: () => <Card className="text-center"><Link to="/">Home</Link></Card>,
})
const lazy = (loader: () => Promise<{ default: any }>) => lazyRouteComponent(loader as any)

const home = createRoute({ getParentRoute: () => root, path: '/', component: lazy(() => import('./routes/home')) })
const campaign = createRoute({ getParentRoute: () => root, path: '/c/$slug', component: lazy(() => import('./routes/campaign')) })
const vref = createRoute({
  getParentRoute: () => root, path: '/v/$ref', component: lazy(() => import('./routes/vref')),
  validateSearch: (s: Record<string, unknown>): { c?: string } => ({ c: typeof s.c === 'string' ? s.c : undefined }),
})
const order = createRoute({
  getParentRoute: () => root, path: '/o/$orderId', component: lazy(() => import('./routes/order')),
  validateSearch: (s: Record<string, unknown>): { t?: string } => ({ t: typeof s.t === 'string' ? s.t : undefined }),
})
const legal = createRoute({ getParentRoute: () => root, path: '/legal/$doc', component: lazy(() => import('./routes/legal')) })
const poster = createRoute({
  getParentRoute: () => root, path: '/poster', component: lazy(() => import('./routes/poster')),
  validateSearch: (s: Record<string, unknown>): { name?: string; link?: string; url?: string } => ({
    name: typeof s.name === 'string' ? s.name : undefined, link: typeof s.link === 'string' ? s.link : undefined, url: typeof s.url === 'string' ? s.url : undefined,
  }),
})
// Agent D areas: each mounts a single default-export component at /x and /x/* (D can do its own sub-routing inside).
const area = (p: string, loader: () => Promise<{ default: any }>) => [
  createRoute({ getParentRoute: () => root, path: p, component: lazy(loader) }),
  createRoute({ getParentRoute: () => root, path: `${p}/$`, component: lazy(loader) }),
]
const areas = [
  ...area('/volunteer', () => import('./routes/volunteer/index')),
  ...area('/admin', () => import('./routes/admin/index')),
  ...area('/super', () => import('./routes/super/index')),
]

const tree = root.addChildren([home, campaign, vref, order, legal, poster, ...areas])
const motionOk = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: no-preference)').matches && typeof document !== 'undefined' && 'startViewTransition' in document
const idx = (l?: { state?: unknown }) => (l?.state as { __TSR_index?: number } | undefined)?.__TSR_index ?? 0
export const router = createRouter({
  routeTree: tree,
  defaultPreload: 'intent',
  defaultPreloadDelay: 0, // touchstart/hover preloads the route chunk immediately so taps feel instant
  defaultPreloadStaleTime: 30_000,
  scrollRestoration: true,
  // Native-style page transitions: fade+rise forward, fade+sink back. Off for reduced motion / unsupported browsers / same-path updates.
  defaultViewTransition: motionOk ? { types: ({ fromLocation, toLocation, pathChanged }) => (pathChanged ? [idx(toLocation) < idx(fromLocation) ? 'rc-back' : 'rc-fwd'] : false) } : false,
})
declare module '@tanstack/react-router' { interface Register { router: typeof router } }
