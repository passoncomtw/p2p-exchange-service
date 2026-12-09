import server from './index'

export const dashboardApi = {
  // { username, role, pendingKycCount, overdueReleaseCount }
  summary: () => server.get('/backend/dashboard').then((r) => r.data.data),
}
