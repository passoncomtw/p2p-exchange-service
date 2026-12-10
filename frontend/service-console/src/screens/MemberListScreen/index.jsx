import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import {
  Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Typography,
} from '@mui/material'
import { membersApi } from 'src/apis/members'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { usePermission } from 'src/hooks/usePermission'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { tokens } from 'src/theme/tokens'
import { LEVEL } from 'src/utils/permissions'
import { formatDateTime, EMPTY } from 'src/utils/format'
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
  const [page, setPage] = useState(1)
  const [suspending, setSuspending] = useState(null)
  const [resuming, setResuming] = useState(null)
  const [busy, setBusy] = useState(false)

  const fetchMembers = useCallback(
    () => membersApi.list({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [page],
  )
  const members = useRequest(fetchMembers)
  const total = members.data?.total ?? 0

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  const onSuspended = () => {
    notify('success', t('member.suspendedNotice', { username: suspending.username }))
    setSuspending(null)
    members.reload()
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
    { key: 'phone', label: t('member.column.phone'), mono: true, render: (m) => m.phone || EMPTY },
    { key: 'completed', label: t('member.column.completed'), align: 'right', mono: true, render: (m) => m.completedOrderCount },
    { key: 'cancelledToday', label: t('member.column.cancelledToday'), align: 'right', mono: true, render: (m) => m.cancelledTodayCount },
    { key: 'status', label: t('member.column.status'), render: (m) => <OrderingStatus member={m} /> },
    ...(canOperate ? [{
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (m) => (m.orderSuspended
        ? <Button variant="outlined" color="inherit" size="small" onClick={() => setResuming(m)}>{t('member.resume')}</Button>
        : <Button variant="outlined" color="inherit" size="small" onClick={() => setSuspending(m)}>{t('member.suspend')}</Button>),
    }] : []),
  ]

  return (
    <PageStack>
      <DataTable columns={columns} rows={members.data?.list} loading={members.loading} error={members.error} minWidth={820} />
      <Pager
        page={page}
        hasNext={page * PAGE_SIZE < total}
        onChange={setPage}
        summary={t('member.summary', { total, page })}
      />
      {/* 關閉時重新查詢：送出失敗（例如他人已先暫停）後列表也會反映最新狀態 */}
      {suspending && <SuspendOrderingDialog member={suspending} onClose={() => { setSuspending(null); members.reload() }} onDone={onSuspended} />}
      {resuming && <ResumeOrderingDialog member={resuming} busy={busy} onCancel={() => setResuming(null)} onConfirm={confirmResume} />}
    </PageStack>
  )
}

export default MemberListScreen
