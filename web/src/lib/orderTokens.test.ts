import { describe, expect, it } from 'vitest'
import { latestOrder, readOrders, saveOrderToken, tokenFor, lastCampaignSlug } from './orderTokens'

const mem = () => { const m = new Map<string, string>(); return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) } }

describe('orderTokens', () => {
  it('returns undefined when missing', () => {
    const s = mem()
    expect(tokenFor('x', s)).toBeUndefined()
    expect(latestOrder(s)).toBeNull()
  })
  it('stores and finds token, keeps legacy lastOrder', () => {
    const s = mem()
    saveOrderToken('o1', 'tok1', 'demo', s, 1)
    expect(tokenFor('o1', s)).toBe('tok1')
    expect(lastCampaignSlug(s)).toBe('demo')
    expect(JSON.parse(s.getItem('rc.lastOrder')!)).toMatchObject({ id: 'o1', t: 'tok1' })
  })
  it('caps at 20 newest', () => {
    const s = mem()
    for (let i = 0; i < 25; i++) saveOrderToken('o' + i, 't' + i, undefined, s, i)
    const all = readOrders(s)
    expect(Object.keys(all)).toHaveLength(20)
    expect(all.o0).toBeUndefined()
    expect(all.o24?.t).toBe('t24')
    expect(latestOrder(s)?.id).toBe('o24')
  })
  it('survives corrupt JSON and wrong shapes', () => {
    const s = mem()
    s.setItem('rc.orders', '{nope')
    expect(readOrders(s)).toEqual({})
    s.setItem('rc.orders', '[1,2]')
    expect(readOrders(s)).toEqual({})
    s.setItem('rc.orders', JSON.stringify({ a: { t: 5 }, b: { t: 'ok', at: 3 } }))
    expect(Object.keys(readOrders(s))).toEqual(['b'])
    saveOrderToken('c', 'tc', undefined, s, 9)
    expect(tokenFor('c', s)).toBe('tc')
  })
  it('does not throw when storage throws', () => {
    const bad = { getItem: () => { throw new Error('x') }, setItem: () => { throw new Error('x') } }
    expect(() => saveOrderToken('a', 'b', undefined, bad)).not.toThrow()
    expect(tokenFor('a', bad)).toBeUndefined()
  })
})
