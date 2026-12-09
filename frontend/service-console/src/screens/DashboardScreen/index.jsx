import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Alert, Box, Button, Paper, Skeleton, Typography } from '@mui/material'
import { useCallback } from 'react'
import { dashboardApi } from 'src/apis/dashboard'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { dashboardApi as mockDashboardApi } from 'src/apis/mock/dashboard'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { MockNotice } from 'src/components/MockNotice'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { usePermission } from 'src/hooks/usePermission'
import { LEVEL } from 'src/utils/permissions'
import { formatDateTime, formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'

const PENDING_PREVIEW_COUNT = 5

const KpiCard = ({ label, value, note, alert }) => (
  <Paper variant="outlined" sx={{ p: '18px 20px' }}>
    <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 28, fontWeight: 600, fontFamily: fontFamily.mono, color: alert ? tokens.danger : tokens.textPrimary }}>
      {value}
    </Typography>
    <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{note}</Typography>
  </Paper>
)

const SectionTitle = ({ children }) => (
  <Typography component="h2" sx={{ fontSize: 17, fontWeight: 500 }}>{children}</Typography>
)

const DashboardScreen = () => {
  const { t } = useTranslation()
  const { data, error } = useRequest(mockDashboardApi.summary)
  // 放行逾時筆數與待審核實名數取自後端，其餘仍為示意資料
  const summary = useRequest(dashboardApi.summary)
  const canOpenOrders = usePermission('orders') !== LEVEL.none
  const canOpenWallet = usePermission('wallet') !== LEVEL.none
  // 無錢包檢視權限（客服）不呼叫，待審核下發顯示 0
  const fetchPendingWithdrawals = useCallback(
    () => (canOpenWallet
      ? cryptoWithdrawalsApi.list({ tab: 'pending_review', limit: PENDING_PREVIEW_COUNT, offset: 0 })
      : Promise.resolve({ list: [], total: 0 })),
    [canOpenWallet],
  )
  const pendingWithdrawals = useRequest(fetchPendingWithdrawals)

  if (error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!data) return <Skeleton variant="rounded" height={160} />

  const overdueCount = summary.data?.overdueReleaseCount
  const kpis = [
    { id: 'turnover', value: formatTwd(data.turnoverTwd) },
    { id: 'completed', value: data.completedCount },
    { id: 'inProgress', value: data.inProgressCount },
    { id: 'abnormal', value: overdueCount ?? EMPTY, alert: overdueCount > 0 },
    { id: 'pendingWithdrawals', value: pendingWithdrawals.data?.total ?? EMPTY },
    { id: 'pendingKyc', value: summary.data?.pendingKycCount ?? EMPTY },
  ]

  const withdrawalColumns = [
    { key: 'orderNo', label: t('wallet.column.withdrawalNo'), mono: true },
    { key: 'username', label: t('wallet.column.applicant') },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => formatDateTime(w.createdAt) },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
      <MockNotice messageKey="dashboard.partialMockNotice" />
      <ViewOnlyNotice module="dashboard" />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(220px, 100%), 1fr))', gap: '14px' }}>
        {kpis.map(({ id, value, alert }) => (
          <KpiCard key={id} label={t(`dashboard.kpi.${id}.label`)} note={t(`dashboard.kpi.${id}.note`)} value={value} alert={alert} />
        ))}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <SectionTitle>{t('dashboard.abnormalOrders')}</SectionTitle>
        {summary.error && <Alert severity="error">{t('common.loadFailed')}</Alert>}
        {overdueCount === 0 && (
          <Paper variant="outlined" sx={{ p: '24px', textAlign: 'center', color: tokens.textMuted }}>{t('dashboard.noAbnormal')}</Paper>
        )}
        {overdueCount > 0 && (
          <Paper variant="outlined" sx={{ p: '14px 18px', display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
            <Typography sx={{ fontSize: 14, color: tokens.danger }}>{t('dashboard.overdueCount', { count: overdueCount })}</Typography>
            {canOpenOrders && (
              <Button component={Link} to="/orders?tab=overdue" variant="outlined" color="inherit">{t('dashboard.viewOverdue')}</Button>
            )}
          </Paper>
        )}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <SectionTitle>{t('dashboard.pendingWithdrawals')}</SectionTitle>
          {canOpenWallet && <Button component={Link} to="/wallet">{t('dashboard.goReview')}</Button>}
        </Box>
        <DataTable
          columns={withdrawalColumns}
          rows={pendingWithdrawals.data?.list}
          loading={pendingWithdrawals.loading}
          error={pendingWithdrawals.error}
          emptyText={t('wallet.withdrawalEmpty')}
        />
      </Box>
    </Box>
  )
}

export default DashboardScreen
