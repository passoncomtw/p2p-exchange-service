// 後端尚無 API 的欄位（商家名稱、成交筆數）由此層提供示意值，不涉及餘額或訂單。

/** 商家放行時限（分鐘） */
export const RELEASE_LIMIT_MINUTES = 15;

/** 後端未提供商家名稱與成交筆數 */
export const demoMerchant = (userId: number) => ({
  name: `商家 #${userId}`,
  initial: '商',
  deals: '[筆數]',
});
