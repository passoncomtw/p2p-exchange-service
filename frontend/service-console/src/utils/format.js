export const EMPTY = '—'

const isBlank = (value) => value === null || value === undefined || value === ''

const groupThousands = (digits) => digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',')

const parseDecimal = (value) => {
  if (isBlank(value)) return null
  const text = typeof value === 'number' ? value.toFixed(8) : String(value)
  const match = text.match(/^(-?)(\d+)(?:\.(\d*))?$/)
  if (!match) return null
  const [, sign, integer, fraction = ''] = match
  return { sign, integer: groupThousands(integer), fraction }
}

// USDT 一律無條件捨去至 2 位；以字串截斷避免浮點進位
export const formatUsdt = (value) => {
  const decimal = parseDecimal(value)
  if (!decimal) return EMPTY
  return `${decimal.sign}${decimal.integer}.${decimal.fraction.padEnd(2, '0').slice(0, 2)}`
}

// 掛單單價：至少 2 位小數，超過 2 位的有效數字完整保留
export const formatPrice = (value) => {
  const decimal = parseDecimal(value)
  if (!decimal) return EMPTY
  return `${decimal.sign}${decimal.integer}.${decimal.fraction.replace(/0+$/, '').padEnd(2, '0')}`
}

export const formatSignedUsdt = (value) => {
  if (!value) return EMPTY
  return `${value > 0 ? '+' : '−'}${formatUsdt(Math.abs(value))}`
}

// 新台幣金額與匯率：最多 2 位小數，以字串截斷避免浮點誤差
export const formatTwd = (value) => {
  const usdtStyle = formatUsdt(value)
  return usdtStyle === EMPTY ? EMPTY : usdtStyle.replace(/\.?0+$/, '')
}

const twoDigits = (number) => String(number).padStart(2, '0')

// 瀏覽器當地時間的「MM/DD HH:mm」；非當年度的資料加上年份
export const formatDateTime = (iso) => {
  if (!iso) return EMPTY
  const date = new Date(iso)
  const monthDay = `${twoDigits(date.getMonth() + 1)}/${twoDigits(date.getDate())}`
  const year = date.getFullYear() === new Date().getFullYear() ? '' : `${date.getFullYear()}/`
  return `${year}${monthDay} ${twoDigits(date.getHours())}:${twoDigits(date.getMinutes())}`
}
