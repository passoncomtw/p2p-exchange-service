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

export const walletApi = {
  listWallets: async (): Promise<AppListWalletsResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<AppListWalletsResponse>>(
      '/app/wallets'
    );
    return response.data.data;
  },

  listLedgers: async (params: ListWalletLedgersParams): Promise<ListWalletLedgersResponse> => {
    const { currency, limit = 20, offset = 0 } = params;
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListWalletLedgersResponse>>(
      `/app/wallets/${currency}/ledgers`,
      { params: { limit, offset } }
    );
    return response.data.data;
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

  listCryptoDeposits: async (limit = 20, offset = 0): Promise<ListCryptoDepositsResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListCryptoDepositsResponse>>(
      '/app/wallets/crypto/deposits',
      { params: { limit, offset } }
    );
    return response.data.data;
  },

  listCryptoWithdrawals: async (limit = 20, offset = 0): Promise<ListCryptoWithdrawalsResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListCryptoWithdrawalsResponse>>(
      '/app/wallets/crypto/withdrawals',
      { params: { limit, offset } }
    );
    return response.data.data;
  },

  fiatDeposit: async (req: FiatDepositRequest): Promise<FiatDepositResponse> => {
    const response = await httpClientWithAuth.postWithToken<ApiResponse<FiatDepositResponse>>(
      '/app/wallets/fiat/deposit',
      req
    );
    return response.data.data;
  },

  listFiatDeposits: async (limit = 20, offset = 0): Promise<ListFiatDepositsResponse> => {
    const response = await httpClientWithAuth.getWithToken<ApiResponse<ListFiatDepositsResponse>>(
      '/app/wallets/fiat/deposits',
      { params: { limit, offset } }
    );
    return response.data.data;
  },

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
