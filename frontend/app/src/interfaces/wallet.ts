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

export interface FiatDepositRequest {
  amount: number;
}

export interface FiatDepositResponse {
  merchant_trade_no: string;
  payment_url: string;
  form_params: Record<string, string>;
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
