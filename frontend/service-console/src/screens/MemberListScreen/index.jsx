import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import {
  Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, TextField, Typography,
} from '@mui/material'
import { membersApi } from 'src/apis/members'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { selectRole, usePermission } from 'src/hooks/usePermission'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { tokens } from 'src/theme/tokens'
import { canManualDeposit, LEVEL } from 'src/utils/permissions'
import { formatDateTime, EMPTY } from 'src/utils/format'
import { ManualDepositDialog } from './ManualDepositDialog'
import { SuspendOrderingDialog } from './SuspendOrderingDialog'

const PAGE_SIZE = 20

const ResumeOrderingDialog = ({ member, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  return (
    <Dialog open onClose={onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t('member.confirm.resume.title')}</DialogTitle>
      <DialogContent>
        <DialogContentText>{t('member.confirm.resume.body', { username: member.username })}</DialogContentText>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" disabled={busy} onClick={onConfirm}>{t('member.resume')}</Button>
      </DialogActions>
    </Dialog>
  )
}

const OrderingStatus = ({ member }) => {
  const { t } = useTranslation()
  if (!member.orderSuspended) return <StatusChip tone="success" label={t('member.status.normal')} />
  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
      <StatusChip tone="warning" label={t('member.status.suspended')} />
      <Typography sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-word' }}>
        {t('member.suspendedReason', { reason: member.orderSuspendReason })}
      </Typography>
      <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>
        {t('member.suspendedAt', { time: formatDateTime(member.orderSuspendedAt) })}
      </Typography>
    </Box>
  )
}

const MemberListScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const canOperate = usePermission('members') === LEVEL.full
  const canDeposit = canManualDeposit(useSelector(selectRole))
  const [keyword, setKeyword] = useState('')
  const [query, setQuery] = useState({ keyword: '', page: 1 })
  const [suspending, setSuspending] = useState(null)
  const [resuming, setResuming] = useState(null)
  const [depositing, setDepositing] = useState(null)
  const [busy, setBusy] = useState(false)

  const fetchMembers = useCallback(
    () => membersApi.list({ keyword: query.keyword, limit: PAGE_SIZE, offset: (query.page - 1) * PAGE_SIZE }),
    [query],
  )
  const members = useRequest(fetchMembers)
  const total = members.data?.total ?? 0

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  const search = (event) => {
    event.preventDefault()
    setQuery({ keyword, page: 1 })
  }

  const reset = () => {
    setKeyword('')
    setQuery({ keyword: '', page: 1 })
  }

  const onSuspended = () => {
    notify('success', t('member.suspendedNotice', { username: suspending.username }))
    setSuspending(null)
    members.reload()
  }

  const onDeposited = ({ currency, amount, availableBalance }) => {
    notify('success', t('member.deposit.done', { username: depositing.username, amount, currency, balance: availableBalance }))
    setDepositing(null)
  }

  // 後端錯誤（例如已恢復）顯示後端訊息；401/403 由全域處理
  const confirmResume = async () => {
    setBusy(true)
    try {
      await membersApi.resumeOrdering(resuming.id)
      notify('success', t('member.resumedNotice', { username: resuming.username }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusy(false)
      setResuming(null)
      members.reload()
    }
  }

  const columns = [
    { key: 'id', label: 'UID', mono: true },
    { key: 'username', label: t('member.column.username') },
    { key: 'email', label: t('member.column.email'), render: (m) => m.email || EMPTY },
    { key: 'phone', label: t('member.column.phone'), mono: true, render: (m) => m.phone || EMPTY },
    { key: 'completed', label: t('member.column.completed'), align: 'right', mono: true, render: (m) => m.completedOrderCount },
    { key: 'cancelledToday', label: t('member.column.cancelledToday'), align: 'right', mono: true, render: (m) => m.cancelledTodayCount },
    { key: 'createdAt', label: t('member.column.createdAt'), mono: true, render: (m) => formatDateTime(m.createdAt) },
    { key: 'status', label: t('member.column.status'), render: (m) => <OrderingStatus member={m} /> },
    ...(canOperate || canDeposit ? [{
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (m) => (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          {canOperate && (m.orderSuspended
            ? <Button variant="outlined" color="inherit" size="small" onClick={() => setResuming(m)}>{t('member.resume')}</Button>
            : <Button variant="outlined" color="error" size="small" onClick={() => setSuspending(m)}>{t('member.suspend')}</Button>)}
          {canDeposit && <Button variant="outlined" color="inherit" size="small" onClick={() => setDepositing(m)}>{t('member.deposit.action')}</Button>}
        </Box>
      ),
    }] : []),
  ]

  return (
    <PageStack>
      <Box component="form" onSubmit={search} sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
        <TextField size="small" label={t('member.keyword')} placeholder={t('member.keywordPlaceholder')} value={keyword} onChange={(e) => setKeyword(e.target.value)} />
        <Button variant="contained" type="submit">{t('member.filter')}</Button>
        <Button color="inherit" onClick={reset}>{t('member.reset')}</Button>
      </Box>
      <DataTable columns={columns} rows={members.data?.list} loading={members.loading} error={members.error} />
      <Pager
        page={query.page}
        hasNext={query.page * PAGE_SIZE < total}
        onChange={(page) => setQuery({ ...query, page })}
        summary={t('member.summary', { total, page: query.page })}
      />
      {/* 關閉時重新查詢：送出失敗（例如他人已先暫停）後列表也會反映最新狀態 */}
      {suspending && <SuspendOrderingDialog member={suspending} onClose={() => { setSuspending(null); members.reload() }} onDone={onSuspended} />}
      {depositing && <ManualDepositDialog member={depositing} onClose={() => setDepositing(null)} onDone={onDeposited} />}
      {resuming && <ResumeOrderingDialog member={resuming} busy={busy} onCancel={() => setResuming(null)} onConfirm={confirmResume} />}
    </PageStack>
  )
}

export default MemberListScreen
