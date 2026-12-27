const items = new Map<string, string>();

/** 瀏覽器沒有等同 Keychain 的安全儲存，因此只存記憶體；重新整理頁面後須重新登入 */
export const secureStorage = {
  getItem: async (key: string): Promise<string | null> => items.get(key) ?? null,
  setItem: async (key: string, value: string): Promise<void> => {
    items.set(key, value);
  },
  deleteItem: async (key: string): Promise<void> => {
    items.delete(key);
  },
};
