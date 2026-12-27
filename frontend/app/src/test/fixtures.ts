import { AxiosError, AxiosHeaders, type InternalAxiosRequestConfig } from 'axios';
import rootReducer from '@/navigation/store/rootReducer';
import type { LoginData, User } from '@/interfaces/store';
import type { AppWalletItem, WalletLedgerItem } from '@/interfaces/wallet';

export type RootState = ReturnType<typeof rootReducer>;

export const initialState: RootState = rootReducer(undefined, { type: '@@test/init' });

/** 使用者看得懂的提示至少含一個中文字；用來排除英文技術訊息 */
export const CHINESE_TEXT = /[\u4e00-\u9fff]/;

export const credentials = { account: '0912345678', password: 'test1234' };
export const registration = { phone: '0912345678', password: 'test1234', agreedTerms: true };

const createUser = (id: number, account: string): User => ({
  id,
  type: 1,
  account,
  name: account,
  email: '',
  createAt: '2026-01-01T00:00:00Z',
  referralCode: '',
  wallet: { status: 1, usefulBalance: 0, guaranteedBalance: 0, freezeBalance: 0 },
});

export const loginDataA: LoginData = {
  access_token: 'token-a',
  expireIn: 86400,
  user: createUser(1, '0912345678'),
};

export const loginDataB: LoginData = {
  access_token: 'token-b',
  expireIn: 86400,
  user: createUser(2, '0987654321'),
};

export const loggedInAuth = (data: LoginData = loginDataA): RootState['auth'] => ({
  isAuthenticated: true,
  user: data.user,
  accessToken: data.access_token,
  expireIn: data.expireIn,
  loading: false,
  error: null,
});

export const createWallet = (availableBalance: string): AppWalletItem => ({
  currency: 'USDT',
  availableBalance,
  frozenBalance: '0',
  withdrawLocked: '0',
  orderLocked: '0',
  depositLocked: '0',
});

export const createLedger = (amount: string): WalletLedgerItem => ({
  type: 'deposit',
  amount,
  balanceAfter: amount,
  refOrderNo: null,
  merchantName: '',
  createdAt: '2026-01-01T00:00:00Z',
});

/** 已登入且錢包已載入過餘額與流水 */
export const loadedState = (data: LoginData = loginDataA): RootState => ({
  ...initialState,
  auth: loggedInAuth(data),
  wallet: {
    ...initialState.wallet,
    wallets: [createWallet('100')],
    ledgers: [createLedger('100')],
    ledgersTotal: 1,
  },
});

export function httpError(
  status: number,
  body: unknown,
  config = { headers: new AxiosHeaders() } as InternalAxiosRequestConfig,
): AxiosError {
  return new AxiosError(
    `Request failed with status code ${status}`,
    status >= 500 ? AxiosError.ERR_BAD_RESPONSE : AxiosError.ERR_BAD_REQUEST,
    config,
    null,
    { status, statusText: '', headers: {}, config, data: body },
  );
}

export const apiError = (status: number, message: string) =>
  httpError(status, { code: 'ERROR', message, data: null });

export const timeoutError = () =>
  new AxiosError('timeout of 10000ms exceeded', AxiosError.ECONNABORTED);

export const networkError = () => new AxiosError('Network Error', AxiosError.ERR_NETWORK);
