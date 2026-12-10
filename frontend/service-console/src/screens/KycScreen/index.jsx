import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { kycApi } from 'src/apis/kyc'
import { useRequest } from 'console-web/hooks/useRequest'
import { useReloadOnBackendEvent } from 'src/hooks/useReloadOnBackendEvent'
import { BACKEND_EVENT } from 'src/constants/events'
import { DataTable } from 'console-web/components/DataTable'
import { MockNotice } from 'console-web/components/MockNotice'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { KYC_STATUS_TONE } from 'src/constants/status'
import { formatDateTime, EMPTY } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { KycDrawer } from './KycDrawer'

const PAGE_SIZE = 20
const TABS = ['pending', 'approved', 'rejected']

const KycScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('pending')
  const [page, setPage] = useState(1)
  const [openUserId, setOpenUserId] = useState(null)

  const fetchApplications = useCallback(
    () => kycApi.list({ status: tab, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [tab, page],
  )
  const { data, loading, error, reload } = useRequest(fetchApplications)
  const total = data?.total ?? 0
  useReloadOnBackendEvent(BACKEND_EVENT.kycReviewChanged, reload)

  const changeTab = (next) => {
    setTab(next)
    setPage(1)
  }

  const columns = [
    { key: 'userId', label: 'UID', mono: true },
    { key: 'phone', label: t('kyc.column.phone'), mono: true, render: (k) => k.phone || EMPTY },
    // 列表沒有姓名，以示意標記占位，實際姓名在詳情
    {
      key: 'name',
      label: t('kyc.column.name'),
      render: () => <Typography component="span" sx={{ fontSize: 13, color: tokens.textMuted }}>{t('kyc.mockCell')}</Typography>,
    },
    { key: 'submittedAt', label: t('kyc.column.submittedAt'), mono: true, render: (k) => formatDateTime(k.submittedAt) },
    {
      key: 'status',
      label: t('kyc.column.status'),
      render: (k) => (
        <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <StatusChip tone={KYC_STATUS_TONE[k.status]} label={t(`kyc.status.${k.status}`, k.status)} />
          {k.status === 'rejected' && k.rejectReason && (
            <Box sx={{ fontSize: 12, color: tokens.textMuted, wordBreak: 'break-word' }}>{k.rejectReason}</Box>
          )}
        </Box>
      ),
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (k) => (
        <Button variant="outlined" color="inherit" size="small" onClick={() => setOpenUserId(k.userId)}>{t('common.view')}</Button>
      ),
    },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('kyc.tabsLabel')}
        value={tab}
        onChange={changeTab}
        options={TABS.map((value) => ({ value, label: t(`kyc.status.${value}`) }))}
      />
      <MockNotice>{t('kyc.nameNotice')}</MockNotice>
      <DataTable columns={columns} rows={data?.list} rowKey="userId" loading={loading} error={error} emptyText={t('kyc.empty')} minWidth={820} />
      <Pager
        page={page}
        hasNext={page * PAGE_SIZE < total}
        onChange={setPage}
        summary={t('kyc.summary', { total, page })}
      />
      {openUserId !== null && (
        <KycDrawer key={openUserId} userId={openUserId} onClose={() => setOpenUserId(null)} onReviewed={reload} />
      )}
    </PageStack>
  )
}

export default KycScreen
