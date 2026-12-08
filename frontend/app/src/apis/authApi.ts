import httpClient from './httpClient';
import type {
  LoginCredentials,
  RegisterCredentials,
  LoginData,
  ApiResponse,
} from '@/interfaces/store';

export const authApi = {
  /**
   * 登入
   * POST /app/auth/login
   * Request:  { username, password }（username 為手機號碼或既有帳號名，後端以手機格式判斷比對方式）
   * Response: { access_token, expireIn, user: { id, account, name } }
   */
  login: async (credentials: LoginCredentials): Promise<LoginData> => {
    const response = await httpClient.post<ApiResponse<LoginData>>('/app/auth/login', {
      username: credentials.account, // App 內部用 account，後端 field 是 username
      password: credentials.password,
    });
    return response.data.data;
  },

  /**
   * 手機號碼註冊
   * POST /app/auth/register
   * Request:  { phone, password, agreedTerms }
   * Response: 與登入相同（user.account 為正規化後的號碼）
   * 錯誤：400 格式或密碼不符、未同意條款；409 號碼已註冊
   */
  register: async (credentials: RegisterCredentials): Promise<LoginData> => {
    const response = await httpClient.post<ApiResponse<LoginData>>('/app/auth/register', {
      phone: credentials.phone,
      password: credentials.password,
      agreedTerms: credentials.agreedTerms,
    });
    return response.data.data;
  },

  /**
   * 登出（後端 JWT 為 stateless，清除本地 token 即可，無需呼叫後端）
   */
  logout: async (): Promise<void> => {
    return Promise.resolve();
  },
};
