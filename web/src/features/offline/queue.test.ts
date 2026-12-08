import { describe, expect, it } from 'vitest'
import { CashQueue, memoryStore, type CashBody, type QueueItem } from './queue'

const body = (n = 1): CashBody => ({ product_id: 'p1', qty: n, buyer_name: 'A', buyer_phone: '9847000000', amount_paise: 10000 * n, client_ts: '2027-01-01T00:00:00Z' })
const err = (status: number) => Object.assign(new Error('e' + status), { status })

describe('CashQueue', () => {
  it('enqueues with a stable idempotency key and flushes in order', async () => {
    const sent: [number, string][] = []
    const q = new CashQueue(memoryStore(), async (b, k) => { sent.push([b.qty, k]) })
    const a = await q.enqueue(body(1), 'x'); const b = await q.enqueue(body(2), 'x')
    await q.flush()
    expect(sent.map((s) => s[0])).toEqual([1, 2])
    expect(sent.map((s) => s[1])).toEqual([a.key, b.key])
    expect(q.snapshot().every((i) => i.state === 'synced')).toBe(true)
    expect(q.pending()).toBe(0)
  })
  it('reuses the same key on retry after a network error and stops the run', async () => {
    const keys: string[] = []; let fail = true
    const q = new CashQueue(memoryStore(), async (_b, k) => { keys.push(k); if (fail) throw err(0) })
    await q.enqueue(body(1), 'x'); await q.enqueue(body(2), 'x')
    await q.flush()
    expect(keys.length).toBe(1) // stopped after first network failure
    expect(q.snapshot().map((i) => i.state)).toEqual(['queued', 'queued'])
    fail = false; await q.flush()
    expect(keys[1]).toBe(keys[0])
    expect(q.pending()).toBe(0)
  })
  it('marks 4xx as failed, continues, and retry re-queues', async () => {
    let bad = true
    const q = new CashQueue(memoryStore(), async (b) => { if (b.qty === 1 && bad) throw err(400) })
    await q.enqueue(body(1), 'x'); await q.enqueue(body(2), 'x')
    await q.flush()
    expect(q.snapshot().map((i) => i.state)).toEqual(['failed', 'synced'])
    bad = false
    await q.retry(q.snapshot()[0]!.key)
    expect(q.snapshot().map((i) => i.state)).toEqual(['synced', 'synced'])
  })
  it('does not run two flushes at once', async () => {
    let calls = 0
    const q = new CashQueue(memoryStore(), async () => { calls++; await new Promise((r) => setTimeout(r, 5)) })
    await q.enqueue(body(), 'x')
    await Promise.all([q.flush(), q.flush(), q.flush()])
    expect(calls).toBe(1)
  })
  it('restores crashed syncing items to queued on load', async () => {
    const s = memoryStore()
    const it: QueueItem = { key: 'k1', body: body(), product_label: 'x', state: 'syncing', attempts: 1, created_at: 1 }
    await s.put(it)
    const q = new CashQueue(s, async () => {})
    await q.whenReady()
    expect(q.snapshot()[0]!.state).toBe('queued')
  })
})
