import { EMPTY, formatDate, formatDateTime, formatPrice, formatTime, taipeiDay } from './format'

describe('formatDateTime', () => {
  it('以台北時間顯示 MM/DD HH:mm，個位數補零且使用 24 小時制', () => {
    expect(formatDateTime('2026-01-04T23:08:00Z')).toBe('01/05 07:08')
    expect(formatDateTime('2026-10-17T15:40:00Z')).toBe('10/17 23:40')
    expect(formatDateTime('2026-10-16T16:00:00Z')).toBe('10/17 00:00')
  })

  it('非當年度不另外標年份', () => {
    expect(formatDateTime('2025-12-31T15:59:00Z')).toBe('12/31 23:59')
  })

  it('只有日期或時間的欄位', () => {
    expect(formatDate('2026-10-16T16:00:00Z')).toBe('10/17')
    expect(formatTime('2026-10-16T16:05:00Z')).toBe('00:05')
    expect(taipeiDay('2026-10-16T16:00:00Z')).toBe('2026-10-17')
  })

  it.each([null, undefined, ''])('沒有時間（%s）顯示佔位符號', (value) => {
    expect(formatDateTime(value)).toBe(EMPTY)
    expect(formatDate(value)).toBe(EMPTY)
  })
})

describe('formatPrice', () => {
  it.each([
    ['32', '32.00'],
    ['32.5', '32.50'],
    [32.45, '32.45'],
    ['32.450000000000000000', '32.45'],
    ['32.4567', '32.4567'],
    ['1234.1', '1,234.10'],
  ])('%s 顯示 %s', (value, expected) => {
    expect(formatPrice(value)).toBe(expected)
  })

  it.each([null, undefined, '', 'abc'])('無效值（%s）顯示佔位符號', (value) => {
    expect(formatPrice(value)).toBe(EMPTY)
  })
})
