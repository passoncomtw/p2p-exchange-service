import { canResolveAnomaly, isValidResolveNote, listParams } from './resolve'

const ORDER = { status: 'pending', orderId: 12 }
const TOP_UP = { status: 'pending' }

describe('付款異常處理規則', () => {
  it.each([
    ['super', ORDER, true],
    ['super', TOP_UP, true],
    ['cs', ORDER, true],
    ['cs', TOP_UP, false],
    ['finance', ORDER, false],
    ['finance', TOP_UP, false],
    ['super', { ...ORDER, status: 'resolved' }, false],
    [undefined, ORDER, false],
  ])('%s 處理 %o：%s', (role, anomaly, expected) => {
    expect(canResolveAnomaly(role, anomaly)).toBe(expected)
  })

  it.each([
    ['', false],
    ['   ', false],
    ['好', true],
    [` ${'處'.repeat(200)} `, true],
    ['處'.repeat(201), false],
    ['𠮷'.repeat(200), true],
  ])('說明 %#：%s', (note, expected) => {
    expect(isValidResolveNote(note)).toBe(expected)
  })

  it('「全部」與未選類型不送出參數', () => {
    expect(listParams({ status: 'all', type: '', page: 1 })).toEqual({ limit: 20, offset: 0 })
    expect(listParams({ status: 'pending', type: 'late_payment', page: 3 })).toEqual({ status: 'pending', type: 'late_payment', limit: 20, offset: 40 })
  })
})
