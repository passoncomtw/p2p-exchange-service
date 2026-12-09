import server from './index'

export const dashboardApi = {
  // { username, role, pendingKycCount, overdueReleaseCount, todayTradeAmount, todayTradeCount,
  //   activeOrderCount, pendingAnomalyCount, pendingWithdrawalCount }
  // 今日以台北時間計算；todayTradeAmount 為新台幣字串
  summary: () => server.get('/backend/dashboard').then((r) => r.data.data),
}
