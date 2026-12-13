import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle } from '@mui/material'
import { fiatWithdrawalsApi } from 'src/apis/fiatWithdrawals'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { MonoText, MutedText, SecondaryText, StrongText } from 'src/components/CellText'
import { FIAT_WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, formatTwd } from 'src/utils/format'
import { RejectWithdrawalDialog } from './RejectWithdrawalDialog'
import { PAGE_SIZE } from './review'

export const FIAT_WITHDRAWAL_STATUSES = ['pending', 'approved', 'rejected', 'all']

// 核可會永久扣除鎖定餘額且無法撤銷，保留二次確認
const ApproveDialog = ({ withdrawal, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  return (
    <Dialog open onClose={busy ? undefined : onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t('wallet.fiat.approveDialog.title', { id: withdrawal.id })}</DialogTitle>
      <DialogContent>
        <DialogContentText>
          {t('wallet.fiat.approveDialog.body', {
            amount: formatTwd(withdrawal.amount),
            bank: `${withdrawal.bankCode} ${withdrawal.bankAccount}`,
            name: withdrawal.accountName,
          })}
        </DialogContentText>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" disabled={busy} onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" disabled={busy} onClick={onConfirm}>{t('wallet.fiat.approve')}</Button>
      </DialogActions>
    </Dialog>
  )
}

// 法幣提領審核：App 已停止建立新申請，此處處理既有資料
export const FiatWithdrawalPanel = ({ canOperate, onChanged }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [status, setStatus] = useState('pending')
  const [page, setPage] = useState(1)
  const [busyId, setBusyId] = useState(null)
  const [approving, setApproving] = useState(null)
  const [rejecting, setRejecting] = useState(null)

  const fetchWithdrawals = useCallback(
    () => fiatWithdrawalsApi.list({ status, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [status, page],
  )
  const withdrawals = useRequest(fetchWithdrawals)
  const total = withdrawals.data?.total ?? 0

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 失敗多半代表他人已先審核（409）：顯示後端訊息，不論成敗都重新載入
  const review = async (withdrawal, request, successKey) => {
    if (busyId !== null) return
    setBusyId(withdrawal.id)
    try {
      await request()
      notify('success', t(successKey, { id: withdrawal.id }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusyId(null)
      setApproving(null)
      setRejecting(null)
      withdrawals.reload()
      onChanged()
    }
  }

  const changeStatus = (next) => {
    setStatus(next)
    setPage(1)
  }

  const columns = [
    { key: 'id', label: t('wallet.fiat.column.id'), mono: true, render: (w) => <MonoText>#{w.id}</MonoText> },
    { key: 'userId', label: t('wallet.fiat.column.userId'), mono: true },
    { key: 'amount', label: t('wallet.fiat.column.amount'), align: 'right', mono: true, render: (w) => <StrongText>{formatTwd(w.amount)}</StrongText> },
    { key: 'bank', label: t('wallet.fiat.column.bank'), mono: true, render: (w) => <SecondaryText>{w.bankCode} {w.bankAccount}</SecondaryText> },
    { key: 'accountName', label: t('wallet.fiat.column.accountName') },
    { key: 'createdAt', label: t('wallet.column.requestedAt'), mono: true, render: (w) => <MutedText>{formatDateTime(w.createdAt)}</MutedText> },
    {
      key: 'status',
      label: t('wallet.column.status'),
      render: (w) => <StatusChip tone={FIAT_WITHDRAWAL_STATUS_TONE[w.status]} label={t(`wallet.fiat.status.${w.status}`, { defaultValue: w.status })} />,
    },
    { key: 'rejectReason', label: t('wallet.fiat.column.rejectReason'), render: (w) => <SecondaryText>{w.rejectReason ?? ''}</SecondaryText> },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (w) => canOperate && w.status === 'pending' && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="contained" size="small" sx={{ px: '14px' }} disabled={busyId === w.id} onClick={() => setApproving(w)}>{t('wallet.fiat.approve')}</Button>
          <Button variant="outlined" color="error" size="small" disabled={busyId === w.id} onClick={() => setRejecting(w)}>{t('wallet.reject')}</Button>
        </Box>
      ),
    },
  ]

  return (
    <>
      <FilterTabs
        label={t('wallet.fiat.statusTabsLabel')}
        value={status}
        onChange={changeStatus}
        options={FIAT_WITHDRAWAL_STATUSES.map((value) => ({ value, label: t(`wallet.fiat.status.${value}`) }))}
      />
      <DataTable columns={columns} rows={withdrawals.data?.list} loading={withdrawals.loading} error={withdrawals.error} emptyText={t('wallet.fiat.empty')} minWidth={1100} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} />
      {approving && (
        <ApproveDialog
          withdrawal={approving}
          busy={busyId !== null}
          onCancel={() => setApproving(null)}
          onConfirm={() => review(approving, () => fiatWithdrawalsApi.approve(approving.id), 'wallet.fiat.approved')}
        />
      )}
      {rejecting && (
        <RejectWithdrawalDialog
          title={t('wallet.fiat.rejectDialog.title', { id: rejecting.id })}
          body={t('wallet.fiat.rejectDialog.body')}
          busy={busyId !== null}
          onCancel={() => setRejecting(null)}
          onSubmit={(reason) => review(rejecting, () => fiatWithdrawalsApi.reject(rejecting.id, reason), 'wallet.fiat.rejected')}
        />
      )}
    </>
  )
}
