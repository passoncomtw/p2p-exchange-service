import type { RegisterCredentials } from "@/interfaces/store";

export const AUTH_SAGA_ACTIONS = {
  LOGIN_REQUEST: 'auth/loginRequest',
  REGISTER_REQUEST: 'auth/registerRequest',
  LOGOUT_REQUEST: 'auth/logoutRequest',
} as const;

export interface LoginRequest {
  account: string;
  password: string;
}

export type RegisterRequest = RegisterCredentials;

export interface LoginSuccess {
  id: string;
  name: string;
}

export const loginRequest = (payload: LoginRequest) => ({
  type: AUTH_SAGA_ACTIONS.LOGIN_REQUEST,
  payload,
});

export const registerRequest = (payload: RegisterRequest) => ({
  type: AUTH_SAGA_ACTIONS.REGISTER_REQUEST,
  payload,
});

export interface LogoutRequest {
  /** 因登入過期而登出，須提示使用者 */
  sessionExpired: boolean;
}

export const logoutRequest = (payload: LogoutRequest = { sessionExpired: false }) => ({
  type: AUTH_SAGA_ACTIONS.LOGOUT_REQUEST,
  payload,
});
