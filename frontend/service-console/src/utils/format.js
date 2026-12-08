export const EMPTY = '—'

const isBlank = (value) => value === null || value === undefined || value === ''

const groupThousands = (digits) => digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',')

// USDT 一律無條件捨去至 2 位；以字串截斷避免浮點進位
export const formatUsdt = (value) => {
  if (isBlank(value)) return EMPTY
  const text = typeof value === 'number' ? value.toFixed(8) : String(value)
  const match = text.match(/^(-?)(\d+)(?:\.(\d*))?$/)
  if (!match) return EMPTY
  const [, sign, integer, fraction = ''] = match
  return `${sign}${groupThousands(integer)}.${fraction.padEnd(2, '0').slice(0, 2)}`
}

export const formatSignedUsdt = (value) => {
  if (!value) return EMPTY
  return `${value > 0 ? '+' : '−'}${formatUsdt(Math.abs(value))}`
}

// 新台幣與單價：最多 2 位小數，以字串截斷避免浮點誤差
export const formatTwd = (value) => {
  const usdtStyle = formatUsdt(value)
  return usdtStyle === EMPTY ? EMPTY : usdtStyle.replace(/\.?0+$/, '')
}

export const formatDateTime = (iso) => (iso ? new Date(iso).toLocaleString() : EMPTY)
