import * as SecureStore from 'expo-secure-store';

/** 機敏資料儲存：iOS Keychain、Android Keystore；web 版見 index.web.ts */
export const secureStorage = {
  getItem: (key: string): Promise<string | null> => SecureStore.getItemAsync(key),
  setItem: (key: string, value: string): Promise<void> => SecureStore.setItemAsync(key, value),
  deleteItem: (key: string): Promise<void> => SecureStore.deleteItemAsync(key),
};
