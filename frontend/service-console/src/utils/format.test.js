import { EMPTY, formatDateTime, formatPrice } from './format'

describe('formatDateTime', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 11, 11, 12, 0))
  })
  afterEach(() => vi.useRealTimers())

  it('當年度顯示 MM/DD HH:mm，個位數補零且使用 24 小時制', () => {
    expect(formatDateTime(new Date(2026, 0, 5, 7, 8).toISOString())).toBe('01/05 07:08')
    expect(formatDateTime(new Date(2026, 9, 17, 23, 40).toISOString())).toBe('10/17 23:40')
    expect(formatDateTime(new Date(2026, 9, 17, 0, 0).toISOString())).toBe('10/17 00:00')
  })

  it('非當年度帶年份', () => {
    expect(formatDateTime(new Date(2025, 11, 31, 23, 59).toISOString())).toBe('2025/12/31 23:59')
    expect(formatDateTime(new Date(2027, 0, 1, 0, 0).toISOString())).toBe('2027/01/01 00:00')
  })

  it.each([null, undefined, ''])('沒有時間（%s）顯示佔位符號', (value) => {
    expect(formatDateTime(value)).toBe(EMPTY)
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
