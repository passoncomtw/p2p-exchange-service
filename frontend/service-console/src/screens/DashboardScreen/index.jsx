import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Alert, Box, Button, Paper, Skeleton, Typography } from '@mui/material'
import { useCallback } from 'react'
import { dashboardApi } from 'src/apis/dashboard'
import { cryptoWithdrawalsApi } from 'src/apis/cryptoWithdrawals'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { usePermission } from 'src/hooks/usePermission'
import { LEVEL } from 'src/utils/permissions'
import { formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'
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
  // 全部指標取自 GET /backend/dashboard，今日以台北時間計算
  const summary = useRequest(dashboardApi.summary)
  const canOpenOrders = usePermission('orders') !== LEVEL.none
  const canOpenWallet = usePermission('wallet') !== LEVEL.none
  // 待審核下發的明細需錢包檢視權限；無權限（客服）不呼叫，只顯示指標數量
  const fetchPendingWithdrawals = useCallback(
    () => (canOpenWallet
      ? cryptoWithdrawalsApi.list({ tab: 'pending_review', limit: PENDING_PREVIEW_COUNT, offset: 0 })
      : Promise.resolve({ list: [], total: 0 })),
    [canOpenWallet],
  )
  const pendingWithdrawals = useRequest(fetchPendingWithdrawals)

  if (summary.error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!summary.data) return <Skeleton variant="rounded" height={160} />

  const data = summary.data
  const kpis = [
    { id: 'turnover', value: formatTwd(data.todayTradeAmount) },
    { id: 'completed', value: data.todayTradeCount },
    { id: 'inProgress', value: data.activeOrderCount },
    { id: 'abnormal', value: data.pendingAnomalyCount, alert: data.pendingAnomalyCount > 0 },
    { id: 'pendingWithdrawals', value: data.pendingWithdrawalCount },
    { id: 'pendingKyc', value: data.pendingKycCount },
  ]
  const overdueCount = data.overdueReleaseCount

  const withdrawalColumns = [
    { key: 'orderNo', label: t('wallet.column.withdrawalNo'), mono: true },
    { key: 'username', label: t('wallet.column.applicant') },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => formatDateTime(w.createdAt) },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '24px' }}>
      <ViewOnlyNotice module="dashboard" />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(220px, 100%), 1fr))', gap: '14px' }}>
        {kpis.map(({ id, value, alert }) => (
          <KpiCard key={id} label={t(`dashboard.kpi.${id}.label`)} note={t(`dashboard.kpi.${id}.note`)} value={value} alert={alert} />
        ))}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <SectionTitle>{t('dashboard.overdueOrders')}</SectionTitle>
        {overdueCount === 0 && (
          <Paper variant="outlined" sx={{ p: '24px', textAlign: 'center', color: tokens.textMuted }}>{t('dashboard.noOverdue')}</Paper>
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
