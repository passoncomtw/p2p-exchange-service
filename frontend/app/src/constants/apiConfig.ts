// 後端 API 位址只有一個來源：EAS build 由 eas.json 各 profile 的 env 指定，本機開發由 .env 設定。
// 未設定時直接報錯，避免開發或測試版本在不知情下連到線上 API。
const configuredBaseUrl = process.env.EXPO_PUBLIC_API_BASE_URL;

if (!configuredBaseUrl) {
  throw new Error('未設定 EXPO_PUBLIC_API_BASE_URL，請依 .env.example 建立 .env');
}

export const API_BASE_URL = configuredBaseUrl.replace(/\/+$/, '');

export const WS_BASE_URL = API_BASE_URL.replace(/^http/, 'ws');
