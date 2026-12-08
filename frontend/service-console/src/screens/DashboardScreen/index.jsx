import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Link } from 'react-router'
import { Alert, Box, Button, Paper, Skeleton, Typography } from '@mui/material'
import { dashboardApi } from 'src/apis/dashboard'
import { dashboardApi as mockDashboardApi } from 'src/apis/mock/dashboard'
import { useRequest } from 'src/hooks/useRequest'
import { pushNotification } from 'src/slices/notificationSlice'
import { DataTable } from 'src/components/DataTable'
import { MockNotice } from 'src/components/MockNotice'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { usePermission } from 'src/hooks/usePermission'
import { LEVEL } from 'src/utils/permissions'
import { OrderDrawer } from 'src/components/OrderDrawer'
import { StatusChip } from 'src/components/StatusChip'
import { ORDER_STATUS_TONE } from 'src/constants/status'
import { formatTwd, formatUsdt, EMPTY } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'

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
  const dispatch = useDispatch()
  const { data, loading, error, reload } = useRequest(mockDashboardApi.summary)
  // 待審核實名數取自後端，其餘仍為示意資料
  const summary = useRequest(dashboardApi.summary)
  const [openOrderNo, setOpenOrderNo] = useState(null)
  const canOperate = usePermission('dashboard') === LEVEL.full
  const canOpenWallet = usePermission('wallet') !== LEVEL.none

  if (error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
  if (!data) return <Skeleton variant="rounded" height={160} />

  const { abnormalOrders, pendingWithdrawals } = data
  const kpis = [
    { id: 'turnover', value: formatTwd(data.turnoverTwd) },
    { id: 'completed', value: data.completedCount },
    { id: 'inProgress', value: data.inProgressCount },
    { id: 'abnormal', value: abnormalOrders.length, alert: abnormalOrders.length > 0 },
    { id: 'pendingWithdrawals', value: pendingWithdrawals.length },
    { id: 'pendingKyc', value: summary.data?.pendingKycCount ?? EMPTY },
  ]

  const notifyMerchant = async (orderNo) => {
    await mockDashboardApi.notifyMerchant(orderNo)
    dispatch(pushNotification({ type: 'success', message: t('dashboard.notified') }))
    reload()
  }

  const withdrawalColumns = [
    { key: 'id', label: t('wallet.column.withdrawalNo'), mono: true },
    { key: 'owner', label: t('wallet.column.applicant') },
    { key: 'amount', label: t('wallet.column.amount'), align: 'right', mono: true, render: (w) => formatUsdt(w.amount) },
    { key: 'time', label: t('wallet.column.requestedAt'), mono: true },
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
        {abnormalOrders.length === 0 && (
          <Paper variant="outlined" sx={{ p: '24px', textAlign: 'center', color: tokens.textMuted }}>{t('dashboard.noAbnormal')}</Paper>
        )}
        {abnormalOrders.map((order) => (
          <Paper key={order.orderNo} variant="outlined" sx={{ p: '14px 18px', display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
            <Box sx={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '12px', fontSize: 14 }}>
              <StatusChip tone={ORDER_STATUS_TONE[order.status]} label={t(`order.status.${order.status}`)} />
              <Box component="span" sx={{ fontFamily: fontFamily.mono }}>{order.orderNo}</Box>
              <span>{order.merchant} · {order.buyer}</span>
              <Box component="span" sx={{ fontWeight: 600 }}>NT$ {formatTwd(order.fiatAmount)}</Box>
            </Box>
            {canOperate && (
              <Button variant="outlined" color="inherit" onClick={() => setOpenOrderNo(order.orderNo)}>{t('dashboard.handle')}</Button>
            )}
          </Paper>
        ))}
      </Box>

      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
          <SectionTitle>{t('dashboard.pendingWithdrawals')}</SectionTitle>
          {canOpenWallet && <Button component={Link} to="/wallet">{t('dashboard.goReview')}</Button>}
        </Box>
        <DataTable columns={withdrawalColumns} rows={pendingWithdrawals} loading={loading} />
      </Box>

      {canOperate && (
        <OrderDrawer order={abnormalOrders.find((o) => o.orderNo === openOrderNo)} onClose={() => setOpenOrderNo(null)}>
          <Button variant="outlined" color="inherit" onClick={() => notifyMerchant(openOrderNo)}>
            {t('order.action.notifyMerchant')}
          </Button>
        </OrderDrawer>
      )}
    </Box>
  )
}

export default DashboardScreen
