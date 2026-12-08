import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Box, Button, TextField } from '@mui/material'
import { membersApi } from 'src/apis/members'
import { userOrderingApi } from 'src/apis/mock/userOrdering'
import { useRequest } from 'src/hooks/useRequest'
import { pushNotification } from 'src/slices/notificationSlice'
import { DataTable } from 'src/components/DataTable'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { formatDateTime, EMPTY } from 'src/utils/format'

const PAGE_SIZE = 20

const MemberListScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [keyword, setKeyword] = useState('')
  const [query, setQuery] = useState({ keyword: '', page: 1 })

  const fetchMembers = useCallback(
    () => membersApi.list({ keyword: query.keyword, limit: PAGE_SIZE, offset: (query.page - 1) * PAGE_SIZE }),
    [query],
  )
  const members = useRequest(fetchMembers)
  const suspended = useRequest(userOrderingApi.suspendedIds)
  const suspendedIds = new Set(suspended.data ?? [])
  const total = members.data?.total ?? 0

  const search = (event) => {
    event.preventDefault()
    setQuery({ keyword, page: 1 })
  }

  const reset = () => {
    setKeyword('')
    setQuery({ keyword: '', page: 1 })
  }

  const toggleOrdering = async (member) => {
    const suspend = !suspendedIds.has(member.id)
    await userOrderingApi.setSuspended(member.id, suspend)
    dispatch(pushNotification({ type: 'info', message: t(suspend ? 'member.suspendedMock' : 'member.resumedMock') }))
    suspended.reload()
  }

  const columns = [
    { key: 'id', label: 'UID', mono: true },
    { key: 'username', label: t('member.column.username') },
    { key: 'email', label: t('member.column.email'), render: (m) => m.email || EMPTY },
    { key: 'phone', label: t('member.column.phone'), render: () => EMPTY },
    { key: 'completed', label: t('member.column.completed'), align: 'right', render: () => EMPTY },
    { key: 'cancelledToday', label: t('member.column.cancelledToday'), align: 'right', render: () => EMPTY },
    { key: 'createdAt', label: t('member.column.createdAt'), mono: true, render: (m) => formatDateTime(m.createdAt) },
    {
      key: 'status',
      label: t('member.column.status'),
      render: (m) => (suspendedIds.has(m.id)
        ? <StatusChip tone="warning" label={t('member.status.suspended')} />
        : <StatusChip tone="success" label={t('member.status.normal')} />),
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (m) => (
        <Button variant="outlined" color="inherit" size="small" onClick={() => toggleOrdering(m)}>
          {t(suspendedIds.has(m.id) ? 'member.resume' : 'member.suspend')}
        </Button>
      ),
    },
  ]

  return (
    <PageStack>
      <MockNotice messageKey="member.orderingMockNotice" />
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
    </PageStack>
  )
}

export default MemberListScreen
