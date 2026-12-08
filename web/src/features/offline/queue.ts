/** Offline cash-order queue. Storage and sender are injected so the logic is unit-testable without IndexedDB or network. */
export type ItemState = 'queued' | 'syncing' | 'synced' | 'failed'

export interface CashBody { product_id: string; qty: number; buyer_name: string; buyer_phone: string; amount_paise: number; client_ts: string }
export interface QueueItem {
  /** Idempotency-Key, generated once at enqueue and reused for every retry. */
  key: string
  body: CashBody
  /** display only */
  product_label: string
  state: ItemState
  attempts: number
  error?: string
  created_at: number
  synced_at?: number
}
export interface QueueStore { all(): Promise<QueueItem[]>; put(i: QueueItem): Promise<void>; del(key: string): Promise<void> }
export type Sender = (body: CashBody, idemKey: string) => Promise<unknown>

export function memoryStore(): QueueStore {
  const m = new Map<string, QueueItem>()
  return { all: async () => [...m.values()].map((i) => ({ ...i })), put: async (i) => { m.set(i.key, { ...i }) }, del: async (k) => { m.delete(k) } }
}

const DB = 'rc-offline', STORE = 'cash'
export function idbStore(): QueueStore {
  let dbp: Promise<IDBDatabase> | null = null
  const db = () => (dbp ??= new Promise((res, rej) => {
    const r = indexedDB.open(DB, 1)
    r.onupgradeneeded = () => r.result.createObjectStore(STORE, { keyPath: 'key' })
    r.onsuccess = () => res(r.result)
    r.onerror = () => rej(r.error)
  }))
  const tx = async <T,>(mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> => {
    const d = await db()
    return new Promise((res, rej) => { const r = f(d.transaction(STORE, mode).objectStore(STORE)); r.onsuccess = () => res(r.result); r.onerror = () => rej(r.error) })
  }
  return {
    all: () => tx('readonly', (s) => s.getAll() as IDBRequest<QueueItem[]>),
    put: async (i) => { await tx('readwrite', (s) => s.put(i)) },
    del: async (k) => { await tx('readwrite', (s) => s.delete(k)) },
  }
}

/** network / server trouble -> keep queued and stop; 401 -> keep queued (re-auth); other 4xx -> failed (user must fix or retry). */
export function classify(e: unknown): 'retry-later' | 'fatal' {
  const s = (e as { status?: number } | null)?.status
  if (s === undefined || s === 0 || s >= 500 || s === 401 || s === 408 || s === 429) return 'retry-later'
  return 'fatal'
}

const KEEP_SYNCED = 20
const newKey = () => globalThis.crypto?.randomUUID?.() ?? `k-${Date.now()}-${Math.random().toString(16).slice(2)}`

export class CashQueue {
  private items: QueueItem[] = []
  private subs = new Set<() => void>()
  private flushing: Promise<void> | null = null
  private ready: Promise<void>
  constructor(private store: QueueStore, private send: Sender, private now: () => number = Date.now) {
    this.ready = this.load()
  }
  private async load() {
    const all = await this.store.all()
    for (const i of all) if (i.state === 'syncing') { i.state = 'queued'; await this.store.put(i) } // crashed mid-flight
    this.items = all.sort((a, b) => a.created_at - b.created_at)
    this.emit()
  }
  private emit() { this.items = [...this.items]; this.subs.forEach((f) => f()) }
  subscribe = (f: () => void) => { this.subs.add(f); return () => { this.subs.delete(f) } }
  /** Newest first, stable reference between changes (for useSyncExternalStore). */
  snapshot = (): readonly QueueItem[] => this.items
  pending(items: readonly QueueItem[] = this.items): number { return items.filter((i) => i.state === 'queued' || i.state === 'syncing' || i.state === 'failed').length }
  async whenReady() { await this.ready }

  async enqueue(body: CashBody, product_label: string): Promise<QueueItem> {
    await this.ready
    const item: QueueItem = { key: newKey(), body, product_label, state: 'queued', attempts: 0, created_at: this.now() }
    await this.store.put(item)
    this.items.push(item); this.emit()
    return item
  }
  private async upd(i: QueueItem, p: Partial<QueueItem>) { Object.assign(i, p); await this.store.put(i); this.emit() }

  /** Sends queued items oldest first, one at a time. Concurrent calls share one run. */
  flush(): Promise<void> {
    if (!this.flushing) this.flushing = this.run().finally(() => { this.flushing = null })
    return this.flushing
  }
  private async run() {
    await this.ready
    for (const i of this.items.filter((x) => x.state === 'queued').sort((a, b) => a.created_at - b.created_at)) {
      await this.upd(i, { state: 'syncing', attempts: i.attempts + 1, error: undefined })
      try {
        await this.send(i.body, i.key)
        await this.upd(i, { state: 'synced', synced_at: this.now() })
      } catch (e) {
        const msg = e instanceof Error ? e.message : String(e)
        if (classify(e) === 'retry-later') { await this.upd(i, { state: 'queued', error: msg }); break }
        await this.upd(i, { state: 'failed', error: msg })
      }
    }
    await this.prune()
  }
  private async prune() {
    const synced = this.items.filter((i) => i.state === 'synced').sort((a, b) => (b.synced_at ?? 0) - (a.synced_at ?? 0))
    for (const i of synced.slice(KEEP_SYNCED)) await this.remove(i.key)
  }
  async retry(key: string) {
    await this.ready
    const i = this.items.find((x) => x.key === key)
    if (i && i.state === 'failed') { await this.upd(i, { state: 'queued', error: undefined }); await this.flush() }
  }
  async remove(key: string) {
    await this.ready
    await this.store.del(key)
    this.items = this.items.filter((i) => i.key !== key); this.emit()
  }
}
