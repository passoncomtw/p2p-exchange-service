import { createSlice, PayloadAction } from '@reduxjs/toolkit';
import type { SagaErrorResult } from '@pkg/utils/sagaHelpers';
import type {
  AppWalletItem,
  CryptoDepositInfo,
  CryptoDepositItem,
  CryptoWithdrawalItem,
  CryptoWithdrawInfo,
  FiatDepositItem,
  FiatDepositPaymentURLResponse,
  WalletLedgerItem,
} from '@/interfaces/wallet';
import {
  emptyResource,
  toFailed,
  toLoaded,
  toLoading,
  type KeyedError,
  type Resource,
  type ResourceMap,
} from './resource';

export interface RecordPage<T> {
  list: T[];
  total: number;
}

interface WalletState {
  wallets: AppWalletItem[];
  /** 區分「尚未載入」與「沒有錢包」 */
  walletsLoaded: boolean;
  walletsLoading: boolean;
  walletsError: string | null;
  ledgers: WalletLedgerItem[];
  ledgersTotal: number;
  ledgersLoading: boolean;
  ledgersError: string | null;
  selectedCurrency: string;
  withdrawals: Resource<RecordPage<CryptoWithdrawalItem>>;
  fiatDeposits: Resource<RecordPage<FiatDepositItem>>;
  cryptoDeposits: Resource<RecordPage<CryptoDepositItem>>;
  depositInfo: Resource<CryptoDepositInfo>;
  withdrawInfo: Resource<CryptoWithdrawInfo>;
  withdrawing: boolean;
  fiatDepositById: ResourceMap<FiatDepositItem>;
  creatingFiatDeposit: boolean;
  cancellingFiatDeposit: boolean;
  /** 一次性付款連結：開啟或離開畫面後即清除 */
  fiatPayment: FiatDepositPaymentURLResponse | null;
  fiatPaymentLoading: boolean;
}

const initialState: WalletState = {
  wallets: [],
  walletsLoaded: false,
  walletsLoading: false,
  walletsError: null,
  ledgers: [],
  ledgersTotal: 0,
  ledgersLoading: false,
  ledgersError: null,
  selectedCurrency: 'USDT',
  withdrawals: emptyResource(),
  fiatDeposits: emptyResource(),
  cryptoDeposits: emptyResource(),
  depositInfo: emptyResource(),
  withdrawInfo: emptyResource(),
  withdrawing: false,
  fiatDepositById: {},
  creatingFiatDeposit: false,
  cancellingFiatDeposit: false,
  fiatPayment: null,
  fiatPaymentLoading: false,
};

const walletSlice = createSlice({
  name: 'wallet',
  initialState,
  reducers: {
    fetchWalletsStart(state) {
      state.walletsLoading = true;
      state.walletsError = null;
    },
    fetchWalletsSuccess(state, action: PayloadAction<AppWalletItem[]>) {
      state.walletsLoading = false;
      state.walletsLoaded = true;
      state.wallets = action.payload;
    },
    fetchWalletsFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.walletsLoading = false;
      state.walletsError = action.payload.message;
    },
    fetchLedgersStart(state) {
      state.ledgersLoading = true;
      state.ledgersError = null;
    },
    fetchLedgersSuccess(
      state,
      action: PayloadAction<{ list: WalletLedgerItem[]; total: number }>
    ) {
      state.ledgersLoading = false;
      state.ledgers = action.payload.list;
      state.ledgersTotal = action.payload.total;
    },
    fetchLedgersFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.ledgersLoading = false;
      state.ledgersError = action.payload.message;
    },
    fetchWithdrawalsStart(state) {
      state.withdrawals = toLoading(state.withdrawals);
    },
    fetchWithdrawalsSuccess(state, action: PayloadAction<RecordPage<CryptoWithdrawalItem>>) {
      state.withdrawals = toLoaded(action.payload);
    },
    fetchWithdrawalsFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.withdrawals = toFailed(state.withdrawals, action.payload);
    },
    fetchFiatDepositsStart(state) {
      state.fiatDeposits = toLoading(state.fiatDeposits);
    },
    fetchFiatDepositsSuccess(state, action: PayloadAction<RecordPage<FiatDepositItem>>) {
      state.fiatDeposits = toLoaded(action.payload);
    },
    fetchFiatDepositsFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.fiatDeposits = toFailed(state.fiatDeposits, action.payload);
    },
    fetchCryptoDepositsStart(state) {
      state.cryptoDeposits = toLoading(state.cryptoDeposits);
    },
    fetchCryptoDepositsSuccess(state, action: PayloadAction<RecordPage<CryptoDepositItem>>) {
      state.cryptoDeposits = toLoaded(action.payload);
    },
    fetchCryptoDepositsFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.cryptoDeposits = toFailed(state.cryptoDeposits, action.payload);
    },
    fetchCryptoDepositInfoStart(state) {
      state.depositInfo = toLoading(state.depositInfo);
    },
    fetchCryptoDepositInfoSuccess(state, action: PayloadAction<CryptoDepositInfo>) {
      state.depositInfo = toLoaded(action.payload);
    },
    fetchCryptoDepositInfoFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.depositInfo = toFailed(state.depositInfo, action.payload);
    },
    fetchCryptoWithdrawInfoStart(state) {
      state.withdrawInfo = toLoading(state.withdrawInfo);
    },
    fetchCryptoWithdrawInfoSuccess(state, action: PayloadAction<CryptoWithdrawInfo>) {
      state.withdrawInfo = toLoaded(action.payload);
    },
    fetchCryptoWithdrawInfoFailure(state, action: PayloadAction<SagaErrorResult>) {
      state.withdrawInfo = toFailed(state.withdrawInfo, action.payload);
    },
    cryptoWithdrawStart(state) {
      state.withdrawing = true;
    },
    cryptoWithdrawSuccess(state) {
      state.withdrawing = false;
    },
    cryptoWithdrawFailure(state, _action: PayloadAction<SagaErrorResult>) {
      state.withdrawing = false;
    },
    fetchFiatDepositStart({ fiatDepositById }, { payload: id }: PayloadAction<number>) {
      fiatDepositById[id] = toLoading(fiatDepositById[id]);
    },
    fetchFiatDepositSuccess({ fiatDepositById }, { payload }: PayloadAction<FiatDepositItem>) {
      fiatDepositById[payload.id] = toLoaded(payload);
    },
    fetchFiatDepositFailure({ fiatDepositById }, { payload }: PayloadAction<KeyedError>) {
      fiatDepositById[payload.id] = toFailed(fiatDepositById[payload.id], payload);
    },
    createFiatDepositStart(state) {
      state.creatingFiatDeposit = true;
    },
    createFiatDepositSuccess(state) {
      state.creatingFiatDeposit = false;
    },
    createFiatDepositFailure(state, _action: PayloadAction<SagaErrorResult>) {
      state.creatingFiatDeposit = false;
    },
    cancelFiatDepositStart(state) {
      state.cancellingFiatDeposit = true;
    },
    cancelFiatDepositSuccess(state) {
      state.cancellingFiatDeposit = false;
    },
    cancelFiatDepositFailure(state, _action: PayloadAction<SagaErrorResult>) {
      state.cancellingFiatDeposit = false;
    },
    fetchFiatPaymentUrlStart(state) {
      state.fiatPaymentLoading = true;
    },
    fetchFiatPaymentUrlSuccess(state, action: PayloadAction<FiatDepositPaymentURLResponse>) {
      state.fiatPaymentLoading = false;
      state.fiatPayment = action.payload;
    },
    fetchFiatPaymentUrlFailure(state, _action: PayloadAction<SagaErrorResult>) {
      state.fiatPaymentLoading = false;
    },
    clearFiatPaymentUrl(state) {
      state.fiatPayment = null;
    },
    setSelectedCurrency(state, action: PayloadAction<string>) {
      state.selectedCurrency = action.payload;
    },
  },
});

export const {
  fetchWalletsStart,
  fetchWalletsSuccess,
  fetchWalletsFailure,
  fetchLedgersStart,
  fetchLedgersSuccess,
  fetchLedgersFailure,
  fetchWithdrawalsStart,
  fetchWithdrawalsSuccess,
  fetchWithdrawalsFailure,
  fetchFiatDepositsStart,
  fetchFiatDepositsSuccess,
  fetchFiatDepositsFailure,
  fetchCryptoDepositsStart,
  fetchCryptoDepositsSuccess,
  fetchCryptoDepositsFailure,
  fetchCryptoDepositInfoStart,
  fetchCryptoDepositInfoSuccess,
  fetchCryptoDepositInfoFailure,
  fetchCryptoWithdrawInfoStart,
  fetchCryptoWithdrawInfoSuccess,
  fetchCryptoWithdrawInfoFailure,
  cryptoWithdrawStart,
  cryptoWithdrawSuccess,
  cryptoWithdrawFailure,
  fetchFiatDepositStart,
  fetchFiatDepositSuccess,
  fetchFiatDepositFailure,
  createFiatDepositStart,
  createFiatDepositSuccess,
  createFiatDepositFailure,
  cancelFiatDepositStart,
  cancelFiatDepositSuccess,
  cancelFiatDepositFailure,
  fetchFiatPaymentUrlStart,
  fetchFiatPaymentUrlSuccess,
  fetchFiatPaymentUrlFailure,
  clearFiatPaymentUrl,
  setSelectedCurrency,
} = walletSlice.actions;

export default walletSlice.reducer;
