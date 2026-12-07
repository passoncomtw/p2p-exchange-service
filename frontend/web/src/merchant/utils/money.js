// 金額一律以十進位字串傳遞，運算使用 18 位小數的 BigInt，不經過浮點數
const SCALE_DIGITS = 18
const SCALE = 10n ** BigInt(SCALE_DIGITS)
const DECIMAL_PATTERN = /^(-?)(\d{1,20})(?:\.(\d{1,18}))?$/

export const EMPTY = '—'

// 不是合法十進位字串時回傳 null
export const parseAmount = (text) => {
  const match = DECIMAL_PATTERN.exec(String(text ?? ''))
  if (!match) return null
  const [, sign, integer, fraction = ''] = match
  const units = BigInt(integer) * SCALE + BigInt(fraction.padEnd(SCALE_DIGITS, '0'))
  return sign ? -units : units
}

export const toUnits = (text) => parseAmount(text) ?? 0n

export const sumUnits = (values) => values.reduce((total, value) => total + toUnits(value), 0n)

export const multiplyUnits = (a, b) => (a * b) / SCALE

const split = (units) => {
  const absolute = units < 0n ? -units : units
  return {
    sign: units < 0n ? '-' : '',
    integer: (absolute / SCALE).toString(),
    fraction: (absolute % SCALE).toString().padStart(SCALE_DIGITS, '0'),
  }
}

const group = (digits) => digits.replace(/\B(?=(\d{3})+(?!\d))/g, ',')

// 無條件捨去至指定位數，回傳可直接送給後端的字串
export const truncateUnits = (units, places) => {
  const { sign, integer, fraction } = split(units)
  const kept = fraction.slice(0, places).replace(/0+$/, '')
  return `${sign}${integer}${kept ? `.${kept}` : ''}`
}

// USDT 顯示：無條件捨去至 2 位
export const formatUnits = (units) => {
  const { sign, integer, fraction } = split(units)
  return `${sign}${group(integer)}.${fraction.slice(0, 2)}`
}

export const formatUsdt = (text) => {
  const units = parseAmount(text)
  return units === null ? EMPTY : formatUnits(units)
}

export const formatSignedUnits = (units) => {
  if (units === 0n) return EMPTY
  return units > 0n ? `+${formatUnits(units)}` : `−${formatUnits(-units)}`
}

// 新台幣與單價：保留實際小數，至少 minPlaces 位
export const formatFiat = (text, minPlaces = 0) => {
  const units = parseAmount(text)
  if (units === null) return EMPTY
  const { sign, integer, fraction } = split(units)
  const kept = fraction.replace(/0+$/, '').padEnd(minPlaces, '0')
  return `${sign}${group(integer)}${kept ? `.${kept}` : ''}`
}
