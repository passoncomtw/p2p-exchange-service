// 金額一律以十進位字串與 BigInt 運算，避免浮點誤差。
const SCALE = 18;
const ZERO = BigInt(0);

type Value = string | number;

function toScaled(value: Value): bigint {
  const text = typeof value === 'number' ? value.toFixed(SCALE) : value.trim();
  const match = /^(-?)(\d+)(?:\.(\d*))?$/.exec(text);
  if (!match) return ZERO;
  const [, sign, integer, fraction = ''] = match;
  const scaled = BigInt(integer + fraction.padEnd(SCALE, '0').slice(0, SCALE));
  return sign ? -scaled : scaled;
}

function fromScaled(scaled: bigint): string {
  const sign = scaled < ZERO ? '-' : '';
  const digits = (scaled < ZERO ? -scaled : scaled).toString().padStart(SCALE + 1, '0');
  return `${sign}${digits.slice(0, -SCALE)}.${digits.slice(-SCALE)}`;
}

const ONE = toScaled('1');

/** 送往後端的金額字串：數字不得出現科學記號且最多 18 位小數；字串原樣送出由後端驗證 */
export function toAmountString(value: Value): string {
  if (typeof value === 'string') return value;
  const text = String(value).includes('e') ? value.toFixed(SCALE) : String(value);
  return text.replace(/(\.\d{18})\d+$/, '$1');
}

const group = (integer: string) => integer.replace(/\B(?=(\d{3})+(?!\d))/g, ',');

/** USDT 顯示：無條件捨去到小數 2 位 */
export function formatUsdt(value: Value): string {
  const [integer, fraction] = fromScaled(toScaled(value)).split('.');
  return `${group(integer)}.${fraction.slice(0, 2)}`;
}

/** 新台幣顯示 */
export function formatTwd(value: Value): string {
  return Number(value).toLocaleString('en-US', { maximumFractionDigits: 2 });
}

export const isPositive = (value: Value) => toScaled(value) > ZERO;

export const compare = (a: Value, b: Value) => {
  const diff = toScaled(a) - toScaled(b);
  return diff > ZERO ? 1 : diff < ZERO ? -1 : 0;
};

export const sum = (values: Value[]) =>
  fromScaled(values.reduce<bigint>((total, v) => total + toScaled(v), ZERO));

/** 新台幣換算 USDT，無條件捨去到小數 18 位 */
export function twdToUsdt(twd: Value, price: Value): string {
  const divisor = toScaled(price);
  return divisor > ZERO ? fromScaled((toScaled(twd) * ONE) / divisor) : '0';
}

/**
 * 下單數量：後端以「數量 x 單價」四捨五入到 18 位檢查單筆下限，
 * 剛好輸入下限且除不盡時，捨去後的數量會低於下限，此時進位一個最小單位。
 */
export function orderUsdtAmount(twd: Value, price: Value, minTwd: Value): string {
  const amount = toScaled(twdToUsdt(twd, price));
  const fiat = (amount * toScaled(price) + ONE / BigInt(2)) / ONE;
  return fromScaled(fiat < toScaled(minTwd) ? amount + BigInt(1) : amount);
}

/** 可下單上限：單筆最高與剩餘金額（取整數元）取小 */
export function maxOrderTwd(remaining: Value, price: Value, max: Value): number {
  const remainingTwd = (toScaled(remaining) * toScaled(price)) / ONE / ONE;
  return Math.min(Number(max), Number(remainingTwd));
}
