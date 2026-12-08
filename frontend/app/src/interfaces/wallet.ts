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
  memo: string;
  network: string;
  currency: string;
  contractAddress: string;
}

export interface CryptoWithdrawRequest {
  toAddress: string;
  amount: string;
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

export interface CryptoWithdrawalItem {
  id: number;
  currency: string;
  amount: string;
  toAddress: string;
  txHash: string | null;
  status: 'pending' | 'broadcasting' | 'confirmed' | 'failed';
  confirmedAt: string | null;
  createdAt: string;
}

export interface ListCryptoWithdrawalsResponse {
  list: CryptoWithdrawalItem[];
  total: number;
}
