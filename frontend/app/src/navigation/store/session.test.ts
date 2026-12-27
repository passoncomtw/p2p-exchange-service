import AsyncStorage from '@react-native-async-storage/async-storage';
import * as SecureStore from 'expo-secure-store';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import type { LoginData } from '@/interfaces/store';
import { loggedInAuth, loginDataA, loginDataB, initialState } from '@/test/fixtures';

vi.mock('redux-devtools-expo-dev-plugin', () => ({ default: () => (createStore: unknown) => createStore }));

const PERSISTED_STATE_KEY = 'persist:root';

let asyncStorage: Map<string, string>;
let secureStore: Map<string, string>;

beforeEach(() => {
  asyncStorage = new Map();
  secureStore = new Map();
  vi.mocked(AsyncStorage.getItem).mockImplementation(async (key) => asyncStorage.get(key) ?? null);
  vi.mocked(AsyncStorage.setItem).mockImplementation(async (key, value) => void asyncStorage.set(key, value));
  vi.mocked(AsyncStorage.multiRemove).mockImplementation(async (keys) => keys.forEach((key) => asyncStorage.delete(key)));
  vi.mocked(SecureStore.getItemAsync).mockImplementation(async (key) => secureStore.get(key) ?? null);
  vi.mocked(SecureStore.setItemAsync).mockImplementation(async (key, value) => void secureStore.set(key, value));
  vi.mocked(SecureStore.deleteItemAsync).mockImplementation(async (key) => void secureStore.delete(key));
});

/** 重新載入所有模組模擬冷啟動；兩個儲存空間沿用上次內容 */
async function launchApp() {
  vi.resetModules();
  // 重新載入後 logger 回到預設等級
  const { default: logger, LogLevel } = await import('@pkg/logger');
  logger.setLevel(LogLevel.NONE);
  const { store, persistor } = await import('./configureStore');
  const { restoreSession } = await import('./session');
  const { authApi } = await import('@/apis');
  const { loginRequest, logoutRequest } = await import('./actions/authActions');
  await vi.waitFor(() => expect(persistor.getState().bootstrapped).toBe(true));
  await restoreSession(store);
  await persistor.flush();

  const waitForAuthenticated = async (expected: boolean) => {
    await vi.waitFor(() => expect(store.getState().auth.isAuthenticated).toBe(expected));
    await persistor.flush();
  };
  return {
    getAuth: () => store.getState().auth,
    async login(data: LoginData) {
      vi.spyOn(authApi, 'login').mockResolvedValue(data);
      store.dispatch(loginRequest({ account: data.user.account, password: 'test1234' }));
      await waitForAuthenticated(true);
    },
    async logout() {
      store.dispatch(logoutRequest());
      await waitForAuthenticated(false);
    },
  };
}

const plainText = () => JSON.stringify([...asyncStorage]);

/** 舊版（token 明文存兩份）留下的 AsyncStorage 內容 */
function installLegacyData(auth: object = loggedInAuth(loginDataA)) {
  asyncStorage.set('authToken', loginDataA.access_token);
  asyncStorage.set('expireIn', '86400');
  asyncStorage.set('user', JSON.stringify(loginDataA.user));
  asyncStorage.set(
    PERSISTED_STATE_KEY,
    JSON.stringify({ auth: JSON.stringify(auth), _persist: JSON.stringify({ version: 1, rehydrated: true }) }),
  );
}

describe('重開 App（#130）', () => {
  test('登入後 token 只存 SecureStore，重開後維持登入', async () => {
    const app = await launchApp();
    await app.login(loginDataA);

    expect(plainText()).not.toContain(loginDataA.access_token);
    expect(plainText()).not.toContain('isAuthenticated');
    expect([...secureStore.values()].join()).toContain(loginDataA.access_token);

    const restarted = await launchApp();
    expect(restarted.getAuth()).toEqual(loggedInAuth(loginDataA));
  });

  test('登出後 SecureStore 沒有 token，重開後停在未登入', async () => {
    const app = await launchApp();
    await app.login(loginDataA);
    await app.logout();

    expect(secureStore.size).toBe(0);
    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  });

  test('從未登入時重開維持未登入', async () => {
    await launchApp();

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  });

  test('讀取 SecureStore 失敗時停在未登入，不拋錯', async () => {
    await (await launchApp()).login(loginDataA);
    vi.mocked(SecureStore.getItemAsync).mockRejectedValue(new Error('keychain error'));

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  });

  test.each(['', '{', 'null', '{}'])('SecureStore 內容損毀時停在未登入：「%s」', async (content) => {
    await (await launchApp()).login(loginDataA);
    [...secureStore.keys()].forEach((key) => secureStore.set(key, content));

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  });

  test('保存 token 失敗時本次仍可登入，重開後須重新登入', async () => {
    const app = await launchApp();
    vi.mocked(SecureStore.setItemAsync).mockRejectedValue(new Error('keychain error'));
    await app.login(loginDataA);

    expect(app.getAuth()).toEqual(loggedInAuth(loginDataA));
    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  });
});

describe('登出時刪除 token 失敗（#136）', () => {
  test('重開後不還原已登出的帳號，並補刪 token', async () => {
    const app = await launchApp();
    await app.login(loginDataA);
    vi.mocked(SecureStore.deleteItemAsync).mockRejectedValueOnce(new Error('keychain error'));
    await app.logout();
    expect(secureStore.size).toBe(1);

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
    expect(secureStore.size).toBe(0);
  });

  test('改以 B 登入且保存失敗時，重開後不會用 A 的 token 還原 B', async () => {
    const app = await launchApp();
    await app.login(loginDataA);
    vi.mocked(SecureStore.deleteItemAsync).mockRejectedValueOnce(new Error('keychain error'));
    await app.logout();
    vi.mocked(SecureStore.setItemAsync).mockRejectedValueOnce(new Error('keychain error'));
    await app.login(loginDataB);

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  });
});

describe('從舊版升級（#130）', () => {
  test('維持登入，並清除所有明文 token', async () => {
    installLegacyData();

    const app = await launchApp();

    expect(app.getAuth()).toEqual(loggedInAuth(loginDataA));
    expect(plainText()).not.toContain(loginDataA.access_token);
    expect([...asyncStorage.keys()]).not.toEqual(expect.arrayContaining(['authToken']));
    expect((await launchApp()).getAuth()).toEqual(loggedInAuth(loginDataA));
  });

  test('移到 SecureStore 失敗時須重新登入，明文 token 仍會清除', async () => {
    installLegacyData();
    vi.mocked(SecureStore.setItemAsync).mockRejectedValue(new Error('keychain error'));

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
    expect(plainText()).not.toContain(loginDataA.access_token);
  });

  test('舊版登入失敗後殘留的 token 不視為已登入', async () => {
    installLegacyData({ ...loggedInAuth(loginDataA), isAuthenticated: false });

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
    expect(plainText()).not.toContain(loginDataA.access_token);
  });

  test('舊資料損毀時停在未登入並清除', async () => {
    installLegacyData();
    asyncStorage.set(PERSISTED_STATE_KEY, `{"auth":"${loginDataA.access_token}`);

    expect((await launchApp()).getAuth()).toEqual(initialState.auth);
    expect(plainText()).not.toContain(loginDataA.access_token);
  });
});

test('iOS 重新安裝後不還原 Keychain 殘留的登入（#130）', async () => {
  await (await launchApp()).login(loginDataA);
  asyncStorage.clear();

  expect((await launchApp()).getAuth()).toEqual(initialState.auth);
  expect(secureStore.size).toBe(0);
});

test('AsyncStorage 無法讀取時仍能啟動並停在未登入', async () => {
  vi.mocked(AsyncStorage.getItem).mockRejectedValue(new Error('storage error'));

  expect((await launchApp()).getAuth()).toEqual(initialState.auth);
});
