// 金額以字串傳遞（後端為 18 位小數），用整數運算避免浮點誤差
const SCALE = 18

const toScaled = (value) => {
  const [integer, fraction = ''] = String(value).split('.')
  return BigInt(integer + fraction.padEnd(SCALE, '0').slice(0, SCALE))
}

const fromScaled = (scaled) => {
  const digits = scaled.toString().padStart(SCALE + 1, '0')
  return `${digits.slice(0, -SCALE)}.${digits.slice(-SCALE)}`
}

export const addDecimal = (a, b) => fromScaled(toScaled(a) + toScaled(b))

export const isSameDecimal = (a, b) => toScaled(a) === toScaled(b)
