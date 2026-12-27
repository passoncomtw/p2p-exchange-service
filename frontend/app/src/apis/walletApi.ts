import { fetchUpTo } from './fetchUpTo';
import { httpClientWithAuth } from './httpClient';
import type { ApiResponse } from '@/interfaces/store';
import type {
  AppListWalletsResponse,
  ListWalletLedgersParams,
  ListWalletLedgersResponse,
  CryptoDepositInfo,
  CryptoWithdrawInfo,
  CryptoWithdrawRequest,
  CryptoWithdrawResponse,
  ListCryptoDepositsResponse,
  ListCryptoWithdrawalsResponse,
  FiatDepositRequest,
  FiatDepositResponse,
  FiatDepositItem,
  FiatDepositPaymentURLResponse,
  ListFiatDepositsResponse,
} from '@/interfaces/wallet';

/** limit 可超過後端單次上限，會自動分批 */
const fetchList = <T>(url: string, limit: number, offset: number) =>
  fetchUpTo<T>(limit, offset, async (pageLimit, pageOffset) => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<{ list: T[]; total: number }>>(url, {
      params: { limit: pageLimit, offset: pageOffset },
    });
    return response.data.data;
  });

export const walletApi = {
  listWallets: async (): Promise<AppListWalletsResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<AppListWalletsResponse>>(
      '/app/wallets'
    );
    return response.data.data;
  },

  listLedgers: async (params: ListWalletLedgersParams): Promise<ListWalletLedgersResponse> => {
    const { currency, limit = 20, offset = 0 } = params;
    return fetchList(`/app/wallets/${currency}/ledgers`, limit, offset);
  },

  getCryptoDepositInfo: async (): Promise<CryptoDepositInfo> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<CryptoDepositInfo>>(
      '/app/wallets/crypto/deposit-info'
    );
    return response.data.data;
  },

  getCryptoWithdrawInfo: async (): Promise<CryptoWithdrawInfo> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<CryptoWithdrawInfo>>(
      '/app/wallets/crypto/withdraw-info'
    );
    return response.data.data;
  },

  cryptoWithdraw: async (req: CryptoWithdrawRequest): Promise<CryptoWithdrawResponse> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<CryptoWithdrawResponse>>(
      '/app/wallets/crypto/withdraw',
      req
    );
    return response.data.data;
  },

  listCryptoDeposits: (limit = 20, offset = 0): Promise<ListCryptoDepositsResponse> =>
    fetchList('/app/wallets/crypto/deposits', limit, offset),

  listCryptoWithdrawals: (limit = 20, offset = 0): Promise<ListCryptoWithdrawalsResponse> =>
    fetchList('/app/wallets/crypto/withdrawals', limit, offset),

  fiatDeposit: async (req: FiatDepositRequest): Promise<FiatDepositResponse> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<FiatDepositResponse>>(
      '/app/wallets/fiat/deposit',
      req
    );
    return response.data.data;
  },

  listFiatDeposits: (limit = 20, offset = 0): Promise<ListFiatDepositsResponse> =>
    fetchList('/app/wallets/fiat/deposits', limit, offset),

  getFiatDeposit: async (id: number): Promise<FiatDepositItem> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<FiatDepositItem>>(
      `/app/wallets/fiat/deposits/${id}`
    );
    return response.data.data;
  },

  refreshFiatDepositPaymentURL: async (id: number): Promise<FiatDepositPaymentURLResponse> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<FiatDepositPaymentURLResponse>>(
      `/app/wallets/fiat/deposits/${id}/payment-url`,
      {}
    );
    return response.data.data;
  },

  cancelFiatDeposit: async (id: number): Promise<void> => {
    await httpClientWithAuth.deleteWithToken(`/app/wallets/fiat/deposits/${id}`);
  },

};
