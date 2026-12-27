import AsyncStorage from '@react-native-async-storage/async-storage';
import { createTransform, type PersistConfig } from 'redux-persist';
import autoMergeLevel2 from 'redux-persist/lib/stateReconciler/autoMergeLevel2';
import type { AuthState } from '@/interfaces/store';
import type rootReducer from './rootReducer';

type RootState = ReturnType<typeof rootReducer>;
type PersistedAuth = Pick<AuthState, 'user' | 'expireIn'>;

const KEY = 'root';

/** redux-persist 在 AsyncStorage 使用的 key */
export const PERSISTED_STATE_KEY = `persist:${KEY}`;

/** token 只存 SecureStore；isAuthenticated 由啟動還原流程依 token 決定，兩者都不寫入 AsyncStorage */
export const toPersistedAuth = ({ user, expireIn }: PersistedAuth): PersistedAuth => ({ user, expireIn });

export const persistConfig: PersistConfig<RootState> = {
  key: KEY,
  storage: AsyncStorage,
  whitelist: ['auth'],
  version: 1,
  transforms: [createTransform(toPersistedAuth, toPersistedAuth, { whitelist: ['auth'] })],
  // 只還原 auth 的部分欄位，其餘維持初始值
  stateReconciler: autoMergeLevel2,
};
