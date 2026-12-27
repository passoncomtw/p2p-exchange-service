import AsyncStorage from '@react-native-async-storage/async-storage';
import type { Store } from '@reduxjs/toolkit';
import type { AuthState, User } from '@/interfaces/store';
import logger from '@pkg/logger';
import { secureStorage } from '@pkg/secureStorage';
import { PERSISTED_STATE_KEY, toPersistedAuth } from './persistConfig';
import { sessionRestored } from './slices/authSlices';

const SESSION_KEY = 'session';
const STORAGE_READY_KEY = 'sessionStorageReady';
/** 舊版登入時另存的明文副本 */
const LEGACY_KEYS = ['authToken', 'expireIn', 'user'];

interface StoredSession {
  userId: User['id'];
  accessToken: string;
}

export const saveSession = (session: StoredSession) =>
  secureStorage.setItem(SESSION_KEY, JSON.stringify(session));

export const clearSession = () => secureStorage.deleteItem(SESSION_KEY);

export const clearPersistedState = () => AsyncStorage.multiRemove([...LEGACY_KEYS, PERSISTED_STATE_KEY]);

/** 舊版把 token 明文存在 redux-persist；移到 SecureStore 後改寫為不含 token 的內容 */
async function migrateLegacyState(serializedState: string) {
  const persistedState = JSON.parse(serializedState);
  if (!persistedState.auth) return;

  const auth: AuthState = JSON.parse(persistedState.auth);
  if (auth.isAuthenticated && auth.accessToken && auth.user) {
    try {
      await saveSession({ userId: auth.user.id, accessToken: auth.accessToken });
    } catch (error) {
      logger.warn('舊版 token 移轉失敗，須重新登入', error);
    }
  }
  await AsyncStorage.setItem(
    PERSISTED_STATE_KEY,
    JSON.stringify({ ...persistedState, auth: JSON.stringify(toPersistedAuth(auth)) }),
  );
}

/**
 * 安裝或升級後首次啟動時整理儲存空間，須在 redux-persist 還原前完成。
 * 沒有任何既有資料代表全新安裝：iOS 解除安裝後 Keychain 仍可能保留舊 token，須清除。
 */
export async function prepareSessionStorage() {
  if (await AsyncStorage.getItem(STORAGE_READY_KEY)) return;

  const serializedState = await AsyncStorage.getItem(PERSISTED_STATE_KEY);
  if (serializedState) {
    try {
      await migrateLegacyState(serializedState);
    } catch (error) {
      logger.warn('舊版登入資料無法移轉，直接清除', error);
      await AsyncStorage.multiRemove([PERSISTED_STATE_KEY]);
    }
  } else {
    await clearSession();
  }
  await AsyncStorage.multiRemove(LEGACY_KEYS);
  await AsyncStorage.setItem(STORAGE_READY_KEY, '1');
}

/**
 * token 只屬於登入當時的使用者。登出會清除已保存的 user，
 * 因此登出時若刪除 token 失敗，下次啟動也不會還原，並在此補刪。
 */
async function loadAccessToken(userId: User['id'] | undefined): Promise<string | null> {
  const serializedSession = await secureStorage.getItem(SESSION_KEY);
  if (!serializedSession) return null;

  const session: StoredSession = JSON.parse(serializedSession);
  if (session.userId === userId) return session.accessToken;

  await clearSession();
  return null;
}

/** 啟動時還原登入；讀取失敗視為未登入 */
export async function restoreSession(store: Pick<Store<{ auth: AuthState }>, 'getState' | 'dispatch'>) {
  let accessToken: string | null = null;
  try {
    accessToken = await loadAccessToken(store.getState().auth.user?.id);
  } catch (error) {
    logger.warn('還原登入失敗，視為未登入', error);
  }
  store.dispatch(sessionRestored(accessToken));
}
