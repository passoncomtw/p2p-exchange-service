import server from './index'

export const dashboardApi = {
  // { username, role, pendingKycCount, overdueReleaseCount, todayTradeAmount, todayTradeCount,
  //   activeOrderCount, pendingAnomalyCount, pendingWithdrawalCount }
  // 今日以台北時間計算；todayTradeAmount 為新台幣字串
  // silent：背景查詢（例如側邊欄徽章）不顯示全畫面 loading
  summary: ({ silent = false } = {}) => server.get('/backend/dashboard', { silent }).then((r) => r.data.data),
}
