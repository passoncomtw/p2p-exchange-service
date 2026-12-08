/** 匯率來源；與後端 pkg/exchangerate.Sources 一致 */
export type ExchangeRateSource = 'binance_currency' | 'binance_fiat_price';

export const EXCHANGE_RATE_SOURCE_LABEL: Record<ExchangeRateSource, string> = {
  binance_currency: '幣安 TWD/USD 匯率',
  binance_fiat_price: '幣安 USDT 報價',
};

/** GET /app/exchange-rate；available 為 false 時沒有 rate 與 updatedAt */
export interface ExchangeRate {
  available: boolean;
  source: ExchangeRateSource;
  /** 1 USDT 可換多少 TWD，十進位字串 */
  rate?: string;
  /** 同步時間（RFC 3339） */
  updatedAt?: string;
}
