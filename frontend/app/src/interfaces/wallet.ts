export interface WalletItem {
  currency: string;
  availableBalance: string;
  frozenBalance: string;
}

export interface WalletLedgerItem {
  type: string;
  amount: string;
  balanceAfter: string;
  refOrderNo: string | null;
  createdAt: string;
}

export interface ListWalletsResponse {
  list: WalletItem[];
}

export interface ListWalletLedgersParams {
  currency: string;
  limit?: number;
  offset?: number;
}

export interface ListWalletLedgersResponse {
  list: WalletLedgerItem[];
  total: number;
}

export interface CryptoDepositInfo {
  address: string;
  /** memoRequired 為 false 時為空字串 */
  memo: string;
  /** false 代表 address 是使用者專屬地址；true 代表平台收款地址，轉帳必須帶 memo */
  memoRequired: boolean;
  network: string;
  currency: string;
  contractAddress: string;
}

export interface CryptoWithdrawRequest {
  toAddress: string;
  /** 自可用額度扣除的總額（含平台手續費） */
  amount: string;
  /** 畫面顯示的手續費；與後端目前設定不同時回 409 */
  expectedFee?: string;
}

export interface CryptoWithdrawInfo {
  currency: string;
  network: string;
  fee: string;
  minAmount: string;
}

export interface CryptoWithdrawResponse {
  id: number;
  status: string;
}

/** POST /app/wallets/fiat/deposit；amount 為新台幣整數元字串 */
export interface FiatDepositRequest {
  amount: string;
}

/** 建立信用卡充值訂單的結果；paymentUrl 為一次性付款頁（5 分鐘內有效、只能開啟一次） */
export interface FiatDepositResponse {
  id: number;
  merchantTradeNo: string;
  status: FiatDepositStatus;
  amount: string;
  /** 建立時固定的匯率（1 USDT 可換多少 TWD） */
  exchangeRate: string;
  rateSource: string;
  rateUpdatedAt: string;
  /** 預計取得（已鎖定）的 USDT */
  expectedUsdt: string;
  expiresAt: string;
  paymentUrl: string;
}

export type FiatDepositStatus = 'pending' | 'paid' | 'failed' | 'expired';

/** 改版前的舊訂單沒有匯率與 USDT 欄位（null） */
export interface FiatDepositItem {
  id: number;
  currency: string;
  amount: string;
  merchantTradeNo: string;
  status: FiatDepositStatus;
  exchangeRate: string | null;
  lockedUsdt: string | null;
  creditedUsdt: string | null;
  paidAmount: string | null;
  paymentType: string | null;
  expiresAt: string | null;
  paidAt: string | null;
  createdAt: string;
}

export interface ListFiatDepositsResponse {
  list: FiatDepositItem[];
  total: number;
}

export interface FiatWithdrawRequest {
  amount: string;
  bank_code: string;
  bank_account: string;
  account_name: string;
}

export interface FiatWithdrawResponse {
  id: number;
  status: string;
}

export interface CryptoDepositItem {
  id: number;
  orderNo: string;
  currency: string;
  amount: string;
  txHash: string;
  status: 'pending' | 'confirmed' | 'failed';
  confirmedAt: string | null;
  createdAt: string;
}

export interface ListCryptoDepositsResponse {
  list: CryptoDepositItem[];
  total: number;
}

export type CryptoWithdrawalStatus = 'reviewing' | 'processing' | 'completed' | 'rejected' | 'failed';

export interface CryptoWithdrawalItem {
  id: number;
  orderNo: string;
  amount: string;
  fee: string;
  receiveAmount: string;
  toAddress: string;
  status: CryptoWithdrawalStatus;
  rejectReason: string | null;
  txHash: string | null;
  confirmedAt: string | null;
  createdAt: string;
}

export interface ListCryptoWithdrawalsResponse {
  list: CryptoWithdrawalItem[];
  total: number;
}
