import { AxiosError, AxiosHeaders, type InternalAxiosRequestConfig } from 'axios';
import rootReducer from '@/navigation/store/rootReducer';
import type { LoginData, User } from '@/interfaces/store';
import type { SystemSettings } from '@/apis/systemSettingsApi';
import type { KycStatus, KycStatusResponse } from '@/interfaces/kyc';
import type { MarketListingItem } from '@/interfaces/listing';
import type { Order } from '@/interfaces/order';
import type {
  AppWalletItem,
  CryptoDepositInfo,
  CryptoWithdrawInfo,
  FiatDepositItem,
  WalletLedgerItem,
} from '@/interfaces/wallet';
import { toLoaded } from '@/navigation/store/slices/resource';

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

export const createKyc = (status: KycStatus): KycStatusResponse => ({
  status,
  rejectReason: '',
  maskedIdNumber: '',
  submittedAt: null,
  reviewedAt: null,
});

export const settings: SystemSettings = {
  paymentTimeLimitMinutes: 15,
  releaseTimeoutMinutes: 15,
  orderMinFiat: '100',
  orderMaxFiat: '10000',
  maxDailyCancellations: 3,
  maxActiveOrders: 1,
  cardDepositMinFiat: 100,
  cardDepositMaxFiat: 50_000,
  withdrawFee: '1',
  withdrawNetworkFee: '1',
  minWithdrawAmount: '10',
};

export const createListing = (overrides: Partial<MarketListingItem> = {}): MarketListingItem => ({
  id: 1,
  userId: 99,
  type: 'sell',
  cryptoCurrency: 'USDT',
  fiatCurrency: 'TWD',
  totalAmount: 1_000,
  remainingAmount: 1_000,
  price: 32.5,
  minOrderFiat: 100,
  maxOrderFiat: 10_000,
  platformFeeBase: 0,
  platformFeeRate: 0,
  paymentFeeBase: 0,
  paymentFeeRate: 0,
  paymentTimeLimit: 15,
  paymentMethodId: null,
  status: 'active',
  createdAt: '2026-01-01T00:00:00Z',
  merchantName: '測試商家',
  completedOrders: 0,
  ...overrides,
});

export const createOrder = (overrides: Partial<Order> = {}): Order => ({
  id: 1,
  orderNo: 'P2P1',
  listingId: 1,
  listingType: 'sell',
  sellerId: 99,
  buyerId: loginDataA.user.id,
  cryptoCurrency: 'USDT',
  fiatCurrency: 'TWD',
  cryptoAmount: 10,
  price: 32.5,
  fiatAmount: 325,
  platformFeeBase: 0,
  platformFeeAmount: 0,
  paymentFeeBase: 0,
  paymentFeeAmount: 0,
  totalFee: 0,
  totalAmount: 325,
  paidAmount: null,
  releasedAmount: null,
  releasableAmount: null,
  paymentMethodId: 1,
  paymentChannel: 'ecpay',
  status: 'matched',
  paymentDeadline: '2026-01-01T00:15:00Z',
  paidAt: null,
  confirmedAt: null,
  completedAt: null,
  cancelledAt: null,
  cancelReason: null,
  releaseDeadline: null,
  releaseOverdue: false,
  createdAt: '2026-01-01T00:00:00Z',
  merchantName: '測試商家',
  paymentMethod: null,
  ...overrides,
});

export const withdrawInfo: CryptoWithdrawInfo = {
  currency: 'USDT',
  network: 'TRC20',
  fee: '1',
  networkFee: '1',
  minAmount: '10',
};

export const depositInfo: CryptoDepositInfo = {
  address: 'TXLAQ63Xg1NAzckPwKHvzw7CSEmLMEqcdj',
  memo: '00000001',
  memoRequired: true,
  network: 'TRC20',
  currency: 'USDT',
  contractAddress: 'TXYZopYRdj2D9XRtbG411XZZ3kM5VkAeBf',
};

export const createFiatDeposit = (overrides: Partial<FiatDepositItem> = {}): FiatDepositItem => ({
  id: 1,
  currency: 'USDT',
  amount: '100',
  merchantTradeNo: 'T1',
  status: 'pending',
  exchangeRate: '32.5',
  lockedUsdt: '3.076923',
  creditedUsdt: null,
  paidAmount: null,
  paymentType: null,
  expiresAt: null,
  paidAt: null,
  createdAt: '2026-01-01T00:00:00Z',
  paymentMethod: 'credit',
  bankCode: null,
  virtualAccount: null,
  paymentExpireAt: null,
  ...overrides,
});

/** 已登入且實名狀態已載入 */
export const kycState = (status: KycStatus): Partial<RootState> => ({
  auth: loggedInAuth(),
  kyc: { status: toLoaded(createKyc(status)), submitting: false },
});

/** 已登入且錢包已載入過餘額與流水 */
export const loadedState = (data: LoginData = loginDataA): RootState => ({
  ...initialState,
  auth: loggedInAuth(data),
  wallet: {
    ...initialState.wallet,
    walletsLoaded: true,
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
