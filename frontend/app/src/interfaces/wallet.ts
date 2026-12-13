export interface WalletItem {
  currency: string;
  availableBalance: string;
  frozenBalance: string;
}

/** App 錢包餘額：含提幣/訂單/充值鎖定明細（三欄合計等於 frozenBalance） */
export interface AppWalletItem extends WalletItem {
  withdrawLocked: string;
  orderLocked: string;
  depositLocked: string;
}

export interface WalletLedgerItem {
  type: string;
  amount: string;
  balanceAfter: string;
  refOrderNo: string | null;
  /** 訂單流水的掛單擁有者商家名稱；其他流水或擁有者非商家為空字串 */
  merchantName: string;
  createdAt: string;
}

export interface ListWalletsResponse {
  list: WalletItem[];
}

export interface AppListWalletsResponse {
  list: AppWalletItem[];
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
  /** 自可用額度扣除的總額（含平台手續費與網路費） */
  amount: string;
  /** 畫面顯示的平台手續費；有帶且與目前設定不同時回 409 */
  expectedFee?: string;
  /** 畫面顯示的鏈上網路費（必填）；空白或與目前設定不同時回 400/409 */
  expectedNetworkFee: string;
}

export interface CryptoWithdrawInfo {
  currency: string;
  network: string;
  fee: string;
  /** 鏈上網路費（USDT） */
  networkFee: string;
  minAmount: string;
}

export interface CryptoWithdrawResponse {
  id: number;
  status: string;
}

/** POST /app/wallets/fiat/deposit；amount 為新台幣整數元字串 */
export interface FiatDepositRequest {
  amount: string;
  /** 付款方式：空值或 credit 為信用卡，atm 為 ATM 虛擬帳號 */
  method?: 'credit' | 'atm';
}

/** 建立充值訂單的結果；paymentUrl 為一次性付款頁（5 分鐘內有效、只能開啟一次） */
export interface FiatDepositResponse {
  id: number;
  merchantTradeNo: string;
  /** credit：信用卡；atm：ATM 虛擬帳號 */
  paymentMethod: 'credit' | 'atm';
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

export type FiatDepositStatus = 'pending' | 'paid' | 'failed' | 'expired' | 'cancelled';

/** 改版前的舊訂單沒有匯率與 USDT 欄位（null）；ATM 訂單有 bankCode/virtualAccount/paymentExpireAt */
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
  /** credit：信用卡；atm：ATM 虛擬帳號 */
  paymentMethod: 'credit' | 'atm';
  bankCode: string | null;
  virtualAccount: string | null;
  paymentExpireAt: string | null;
}

/** POST /app/wallets/fiat/deposits/:id/payment-url 重取付款頁連結的結果 */
export interface FiatDepositPaymentURLResponse {
  id: number;
  paymentUrl: string;
}

export interface ListFiatDepositsResponse {
  list: FiatDepositItem[];
  total: number;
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
  /** 鏈上網路費（USDT） */
  networkFee: string;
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
