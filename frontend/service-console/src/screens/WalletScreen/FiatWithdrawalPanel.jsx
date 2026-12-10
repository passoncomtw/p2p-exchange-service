import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Typography } from '@mui/material'
import { fiatWithdrawalsApi } from 'src/apis/fiatWithdrawals'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { InfoGrid } from 'console-web/components/InfoGrid'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { FIAT_WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { EMPTY, formatDateTime, formatTwd } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { RejectWithdrawalDialog } from './RejectWithdrawalDialog'
import { canReviewFiatWithdrawal, FIAT_WITHDRAWAL_STATUSES, PAGE_SIZE } from './review'

const withdrawalNo = (w) => `#${w.id}`

// 核可前再次列出匯款資訊；核可後凍結金額永久扣除，款項由線下匯款撥付
const ApproveDialog = ({ withdrawal, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t('wallet.fiat.approveDialog.title', { no: withdrawalNo(withdrawal) })}</DialogTitle>
      <DialogContent sx={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
        <DialogContentText>{t('wallet.fiat.approveDialog.body')}</DialogContentText>
        <InfoGrid
          items={[
            { label: t('wallet.fiat.column.user'), value: `#${withdrawal.userId}` },
            { label: t('wallet.fiat.column.amount'), value: `NT$ ${formatTwd(withdrawal.amount)}` },
            { label: t('wallet.fiat.column.bankCode'), value: withdrawal.bankCode },
            { label: t('wallet.fiat.column.bankAccount'), value: withdrawal.bankAccount },
            { label: t('wallet.fiat.column.accountName'), value: withdrawal.accountName },
          ]}
        />
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" disabled={busy} onClick={onConfirm}>{t('wallet.fiat.approve')}</Button>
      </DialogActions>
    </Dialog>
  )
}

export const FiatWithdrawalPanel = ({ canOperate }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [status, setStatus] = useState('pending')
  const [page, setPage] = useState(1)
  const [approving, setApproving] = useState(null)
  const [rejecting, setRejecting] = useState(null)
  const [busy, setBusy] = useState(false)

  const fetchWithdrawals = useCallback(
    () => fiatWithdrawalsApi.list({ status, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [status, page],
  )
  const withdrawals = useRequest(fetchWithdrawals)
  const total = withdrawals.data?.total ?? 0
  const { reload } = withdrawals

  useBackendWebSocket(useCallback((msg) => {
    if (msg.type === 'fiat.withdrawal.created') reload()
  }, [reload]))

  const changeStatus = (next) => {
    setStatus(next)
    setPage(1)
  }

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 失敗多半代表他人已先審核（409）：顯示後端訊息，不論成敗都重新載入最新狀態
  const review = async (withdrawal, request, successKey) => {
    if (busy) return
    setBusy(true)
    try {
      await request()
      notify('success', t(successKey, { no: withdrawalNo(withdrawal) }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusy(false)
      setApproving(null)
      setRejecting(null)
      withdrawals.reload()
    }
  }

  const approve = () => review(approving, () => fiatWithdrawalsApi.approve(approving.id), 'wallet.fiat.approved')
  const reject = (reason) => review(rejecting, () => fiatWithdrawalsApi.reject(rejecting.id, reason), 'wallet.fiat.rejected')

  const columns = [
    { key: 'id', label: t('wallet.fiat.column.no'), mono: true, render: withdrawalNo },
    { key: 'userId', label: t('wallet.fiat.column.user'), mono: true, render: (w) => `#${w.userId}` },
    { key: 'amount', label: t('wallet.fiat.column.amount'), align: 'right', mono: true, render: (w) => formatTwd(w.amount) },
    { key: 'bankCode', label: t('wallet.fiat.column.bankCode'), mono: true },
    { key: 'bankAccount', label: t('wallet.fiat.column.bankAccount'), mono: true },
    { key: 'accountName', label: t('wallet.fiat.column.accountName') },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => formatDateTime(w.createdAt) },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (w) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <StatusChip tone={FIAT_WITHDRAWAL_STATUS_TONE[w.status]} label={t(`wallet.fiat.status.${w.status}`, { defaultValue: w.status })} />
          {w.rejectReason && <Box sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-word' }}>{w.rejectReason}</Box>}
        </Box>
      ),
    },
    { key: 'reviewedBy', label: t('wallet.column.reviewer'), mono: true, render: (w) => (w.reviewedBy ? `#${w.reviewedBy}` : EMPTY) },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (w) => canOperate && canReviewFiatWithdrawal(w) && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="contained" size="small" disabled={busy} onClick={() => setApproving(w)}>{t('wallet.fiat.approve')}</Button>
          <Button variant="outlined" color="error" size="small" disabled={busy} onClick={() => setRejecting(w)}>{t('wallet.reject')}</Button>
        </Box>
      ),
    },
  ]

  return (
    <>
      <FilterTabs
        label={t('wallet.fiat.statusLabel')}
        value={status}
        onChange={changeStatus}
        options={FIAT_WITHDRAWAL_STATUSES.map((value) => ({
          value,
          label: value === 'all' ? t('common.all') : t(`wallet.fiat.status.${value}`),
        }))}
      />
      <DataTable columns={columns} rows={withdrawals.data?.list} loading={withdrawals.loading} error={withdrawals.error} emptyText={t('wallet.fiat.empty')} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} summary={t('wallet.summary', { total, page })} />
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('wallet.fiat.hint')}</Typography>
      {approving && <ApproveDialog withdrawal={approving} busy={busy} onCancel={() => setApproving(null)} onConfirm={approve} />}
      {rejecting && (
        <RejectWithdrawalDialog
          title={t('wallet.fiat.rejectTitle', { no: withdrawalNo(rejecting) })}
          body={t('wallet.fiat.rejectBody')}
          busy={busy}
          onCancel={() => setRejecting(null)}
          onSubmit={reject}
        />
      )}
    </>
  )
}
