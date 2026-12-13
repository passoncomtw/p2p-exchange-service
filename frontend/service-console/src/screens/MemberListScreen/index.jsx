import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch, useSelector } from 'react-redux'
import { Box, Button } from '@mui/material'
import { membersApi } from 'src/apis/members'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { selectRole, usePermission } from 'src/hooks/usePermission'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { SmallText } from 'src/components/CellText'
import { canManualDeposit, LEVEL } from 'src/utils/permissions'
import { EMPTY } from 'src/utils/format'
import { SuspendOrderingDialog } from './SuspendOrderingDialog'
import { ManualDepositDialog } from './ManualDepositDialog'

const PAGE_SIZE = 20

const OrderingStatus = ({ member }) => {
  const { t } = useTranslation()
  return member.orderSuspended
    ? <StatusChip tone="warning" label={t('member.status.suspended')} />
    : <StatusChip tone="success" label={t('member.status.normal')} />
}

const MemberListScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const canOperate = usePermission('members') === LEVEL.full
  const canDeposit = canManualDeposit(useSelector(selectRole))
  const [page, setPage] = useState(1)
  const [suspending, setSuspending] = useState(null)
  const [depositing, setDepositing] = useState(null)
  const [busyId, setBusyId] = useState(null)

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

  const onDeposited = ({ currency, amount }) => {
    notify('success', t('member.deposit.done', { id: depositing.id, amount, currency }))
    setDepositing(null)
  }

  // 後端錯誤（例如已恢復）顯示後端訊息；401/403 由全域處理
  const resume = async (member) => {
    setBusyId(member.id)
    try {
      await membersApi.resumeOrdering(member.id)
      notify('success', t('member.resumedNotice', { username: member.username }))
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusyId(null)
      members.reload()
    }
  }

  const columns = [
    { key: 'id', label: 'UID', mono: true, render: (m) => <SmallText>{m.id}</SmallText> },
    { key: 'phone', label: t('member.column.phone'), mono: true, render: (m) => m.phone || EMPTY },
    { key: 'completed', label: t('member.column.completed'), align: 'right', mono: true, render: (m) => m.completedOrderCount },
    { key: 'cancelledToday', label: t('member.column.cancelledToday'), align: 'right', mono: true, render: (m) => m.cancelledTodayCount },
    { key: 'status', label: t('member.column.status'), render: (m) => <OrderingStatus member={m} /> },
    ...(canOperate || canDeposit ? [{
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (m) => (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          {canDeposit && <Button variant="outlined" color="inherit" size="small" onClick={() => setDepositing(m)}>{t('member.deposit.action')}</Button>}
          {canOperate && (m.orderSuspended
            ? <Button variant="outlined" color="inherit" size="small" disabled={busyId !== null} onClick={() => resume(m)}>{t('member.resume')}</Button>
            : <Button variant="outlined" color="inherit" size="small" onClick={() => setSuspending(m)}>{t('member.suspend')}</Button>)}
        </Box>
      ),
    }] : []),
  ]

  return (
    <PageStack>
      <DataTable columns={columns} rows={members.data?.list} loading={members.loading} error={members.error} minWidth={820} />
      <Pager page={page} hasNext={page * PAGE_SIZE < total} onChange={setPage} />
      {/* 關閉時重新查詢：送出失敗（例如他人已先暫停）後列表也會反映最新狀態 */}
      {depositing && <ManualDepositDialog member={depositing} onClose={() => setDepositing(null)} onDone={onDeposited} />}
      {suspending && <SuspendOrderingDialog member={suspending} onClose={() => { setSuspending(null); members.reload() }} onDone={onSuspended} />}
    </PageStack>
  )
}

export default MemberListScreen
