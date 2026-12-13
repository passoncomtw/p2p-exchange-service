// Vite ESM 環境下 redux-persist/lib/storage 的 default export 解析不正確，手動建立 adapter
const storage = {
  getItem: (key) => Promise.resolve(window.localStorage.getItem(key)),
  setItem: (key, value) => Promise.resolve(window.localStorage.setItem(key, value)),
  removeItem: (key) => Promise.resolve(window.localStorage.removeItem(key)),
}

export default storage
