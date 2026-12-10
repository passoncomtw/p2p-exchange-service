import { useCallback, useState } from 'react'
import { useDispatch } from 'react-redux'
import { useTranslation } from 'react-i18next'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Paper, Skeleton, Typography,
} from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { DetailDrawer } from 'console-web/components/DetailDrawer'
import { InfoGrid } from 'console-web/components/InfoGrid'
import { StatusChip } from 'src/components/StatusChip'
import { TemporaryPasswordDialog } from 'src/components/TemporaryPasswordDialog'
import { CHAIN_DEPOSIT_STATUS_TONE, CHAIN_WITHDRAWAL_STATUS_TONE, MERCHANT_STATUS_TONE } from 'src/constants/status'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { EMPTY, formatDateTime, formatUsdt } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'

const SUSPENDED = 'suspended'

const RECORD_KIND = {
  deposit: { tone: CHAIN_DEPOSIT_STATUS_TONE, sign: '+' },
  withdraw: { tone: CHAIN_WITHDRAWAL_STATUS_TONE, sign: '−' },
}

// 確認後的操作與成功提示；resetPassword 另顯示臨時密碼
const ACTIONS = {
  suspend: { request: merchantsApi.suspend, successKey: 'merchant.notice.suspended', danger: true },
  resume: { request: merchantsApi.resume, successKey: 'merchant.notice.resumed' },
  resetPassword: { request: merchantsApi.resetPassword },
  resetTotp: { request: merchantsApi.resetTotp, successKey: 'merchant.notice.totpReset', danger: true },
}

const toRecords = (detail) => [
  ...(detail.recentDeposits ?? []).map((d) => ({ ...d, kind: 'deposit', key: `D${d.id}` })),
  ...(detail.recentWithdrawals ?? []).map((w) => ({ ...w, kind: 'withdraw', key: `W${w.id}` })),
].sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt))

const Records = ({ detail }) => {
  const { t } = useTranslation()
  const records = toRecords(detail)

  if (records.length === 0) {
    return <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('merchant.noRecords')}</Typography>
  }

  return records.map((record) => (
    <Box key={record.key} sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '10px', py: '10px', borderBottom: `1px solid ${tokens.bgSubtle}`, fontSize: 14 }}>
      <Box sx={{ minWidth: 0 }}>
        <div>{t(`merchant.recordKind.${record.kind}`)} #{record.id}</div>
        <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{formatDateTime(record.createdAt)}</Box>
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
        <Box sx={{ fontWeight: 600, fontFamily: fontFamily.mono }}>{RECORD_KIND[record.kind].sign}{formatUsdt(record.amount)}</Box>
        <StatusChip
          tone={RECORD_KIND[record.kind].tone[record.status]}
          label={t(`merchant.recordStatus.${record.kind}.${record.status}`, { defaultValue: record.status })}
        />
      </Box>
    </Box>
  ))
}

const Stats = ({ stats }) => {
  const { t } = useTranslation()
  const items = [
    [t('merchant.stats.activeListings'), stats.activeListings],
    [t('merchant.stats.pausedListings'), stats.pausedListings],
    [t('merchant.stats.lockedAmount'), formatUsdt(stats.lockedAmount)],
    [t('merchant.stats.matchedOrders'), stats.matchedOrders],
    [t('merchant.stats.paidOrders'), stats.paidOrders],
  ]
  return (
    <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(140px, 100%), 1fr))', gap: '10px' }}>
      {items.map(([label, value]) => (
        <Paper key={label} variant="outlined" sx={{ p: '12px 14px' }}>
          <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
          <Typography sx={{ fontSize: 20, fontWeight: 600, fontFamily: fontFamily.mono, wordBreak: 'break-all' }}>{value}</Typography>
        </Paper>
      ))}
    </Box>
  )
}

// 停權的確認內容使用開啟視窗當下重新取得的訂單數
const ConfirmDialog = ({ pending, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  if (!pending) return null
  const { action, merchant, stats } = pending
  const params = { name: merchant.name, active: stats?.activeListings, matched: stats?.matchedOrders, paid: stats?.paidOrders }
  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="sm">
      <DialogTitle>{t(`merchant.confirm.${action}.title`)}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <DialogContentText>{t(`merchant.confirm.${action}.body`, params)}</DialogContentText>
        {action === 'suspend' && (
          <Alert severity={stats.matchedOrders + stats.paidOrders > 0 ? 'warning' : 'info'}>{t('merchant.confirm.suspend.orders', params)}</Alert>
        )}
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" color={ACTIONS[action].danger ? 'error' : 'primary'} disabled={busy} onClick={onConfirm}>
          {t(`merchant.action.${action}`)}
        </Button>
      </DialogActions>
    </Dialog>
  )
}

export const MerchantDrawer = ({ merchantId, onClose, onChanged }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const fetchDetail = useCallback(() => merchantsApi.detail(merchantId), [merchantId])
  const detail = useRequest(fetchDetail)
  const [pending, setPending] = useState(null)
  const [busy, setBusy] = useState(false)
  // 臨時密碼只存在這個元件的狀態，關閉對話框即清除，不寫入 store 或任何儲存空間
  const [issued, setIssued] = useState(null)

  const merchant = detail.data
  const notify = (type, message) => dispatch(pushNotification({ type, message }))
  const notifyError = (requestError) => {
    if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
  }

  const ask = async (action) => {
    if (action !== 'suspend') {
      setPending({ action, merchant })
      return
    }
    setBusy(true)
    try {
      const fresh = await merchantsApi.detail(merchant.id)
      setPending({ action, merchant: fresh, stats: fresh.stats })
    } catch (requestError) {
      notifyError(requestError)
    } finally {
      setBusy(false)
    }
  }

  const confirm = async () => {
    const { action } = pending
    const { request, successKey } = ACTIONS[action]
    setBusy(true)
    try {
      const result = await request(merchant.id)
      if (action === 'resetPassword') setIssued({ loginEmail: result.loginEmail, temporaryPassword: result.temporaryPassword })
      if (successKey) notify('success', t(successKey, { name: merchant.name }))
    } catch (requestError) {
      notifyError(requestError)
    } finally {
      setBusy(false)
      setPending(null)
      detail.reload()
      onChanged()
    }
  }

  const renderBody = () => {
    if (detail.error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
    if (!merchant) return <Skeleton variant="rounded" height={240} />
    const suspended = merchant.status === SUSPENDED
    return (
      <>
        <InfoGrid
          items={[
            { label: t('merchant.column.id'), value: merchant.id },
            { label: t('merchant.form.legalEntity'), value: merchant.legalEntity },
            { label: t('merchant.form.taxId'), value: merchant.taxId },
            { label: t('merchant.form.contactName'), value: merchant.contactName },
            { label: t('merchant.form.contactPhone'), value: merchant.contactPhone },
            { label: t('merchant.column.email'), value: merchant.loginEmail },
            { label: t('merchant.column.since'), value: formatDateTime(merchant.createdAt) },
            { label: t('merchant.detail.setup'), value: t(merchant.mustChangePassword ? 'merchant.detail.mustChangePassword' : 'merchant.detail.passwordChanged') },
            { label: t('merchant.detail.totp'), value: t(merchant.totpBound ? 'merchant.detail.totpBound' : 'merchant.detail.totpUnbound') },
            ...(suspended ? [{ label: t('merchant.detail.statusBeforeSuspend'), value: t(`merchant.status.${merchant.statusBeforeSuspend}`, { defaultValue: merchant.statusBeforeSuspend || EMPTY }) }] : []),
          ]}
        />
        <Stats stats={merchant.stats} />
        <Box component="section">
          <Typography component="h3" sx={{ fontSize: 15, fontWeight: 600 }}>{t('merchant.records')}</Typography>
          <Records detail={merchant} />
        </Box>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
          {suspended
            ? <Button variant="outlined" color="inherit" disabled={busy} onClick={() => ask('resume')}>{t('merchant.action.resume')}</Button>
            : <Button variant="outlined" color="error" disabled={busy} onClick={() => ask('suspend')}>{t('merchant.action.suspend')}</Button>}
          <Button variant="outlined" color="inherit" disabled={busy} onClick={() => ask('resetPassword')}>{t('merchant.action.resetPassword')}</Button>
          {merchant.totpBound && (
            <Button variant="outlined" color="inherit" disabled={busy} onClick={() => ask('resetTotp')}>{t('merchant.action.resetTotp')}</Button>
          )}
        </Box>
        <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t('merchant.banHint')}</Typography>
      </>
    )
  }

  return (
    <DetailDrawer
      open
      width={560}
      onClose={onClose}
      title={merchant?.name ?? t('merchant.detail.title')}
      status={merchant && <StatusChip tone={MERCHANT_STATUS_TONE[merchant.status]} label={t(`merchant.status.${merchant.status}`, { defaultValue: merchant.status })} />}
    >
      {renderBody()}
      <ConfirmDialog pending={pending} busy={busy} onCancel={() => setPending(null)} onConfirm={confirm} />
      {issued && (
        <TemporaryPasswordDialog
          username={issued.loginEmail}
          temporaryPassword={issued.temporaryPassword}
          onClose={() => setIssued(null)}
        />
      )}
    </DetailDrawer>
  )
}
