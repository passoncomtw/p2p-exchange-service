import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@mui/material'
import { kycApi } from 'src/apis/kyc'
import { useRequest } from 'console-web/hooks/useRequest'
import { useReloadOnBackendEvent } from 'src/hooks/useReloadOnBackendEvent'
import { BACKEND_EVENT } from 'src/constants/events'
import { DataTable } from 'console-web/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { KYC_STATUS_TONE } from 'src/constants/status'
import { MutedText, SmallText } from 'src/components/CellText'
import { fetchAll, paginate } from 'src/utils/fetchAll'
import { formatDateTime, EMPTY } from 'src/utils/format'
import { KycDrawer } from './KycDrawer'

const PAGE_SIZE = 20
const TABS = ['pending', 'approved', 'rejected']

const fetchApplications = async () => (await fetchAll(kycApi.list, { status: '' })).list

const KycScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('pending')
  const [page, setPage] = useState(1)
  const [openUserId, setOpenUserId] = useState(null)

  const { data, loading, error, reload } = useRequest(fetchApplications)
  const applications = data ?? []
  const { rows, hasNext } = paginate(applications.filter((k) => k.status === tab), page, PAGE_SIZE)
  useReloadOnBackendEvent(BACKEND_EVENT.kycReviewChanged, reload)

  const changeTab = (next) => {
    setTab(next)
    setPage(1)
  }

  const columns = [
    { key: 'userId', label: 'UID', mono: true, render: (k) => <SmallText>{k.userId}</SmallText> },
    { key: 'phone', label: t('kyc.column.phone'), mono: true, render: (k) => k.phone || EMPTY },
    // 列表端點只回遮蔽姓名；不逐筆查詳情，避免解密個資並寫入查看紀錄
    { key: 'name', label: t('kyc.column.name'), render: (k) => k.maskedName || EMPTY },
    { key: 'submittedAt', label: t('kyc.column.submittedAt'), mono: true, render: (k) => <MutedText>{formatDateTime(k.submittedAt)}</MutedText> },
    {
      key: 'status',
      label: t('kyc.column.status'),
      render: (k) => <StatusChip tone={KYC_STATUS_TONE[k.status]} label={t(`kyc.status.${k.status}`, k.status)} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (k) => (
        <Button variant="outlined" color="inherit" size="small" sx={{ px: '14px' }} onClick={() => setOpenUserId(k.userId)}>{t('common.view')}</Button>
      ),
    },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('kyc.tabsLabel')}
        value={tab}
        onChange={changeTab}
        options={TABS.map((value) => ({
          value,
          label: t(`kyc.status.${value}`),
          count: applications.filter((k) => k.status === value).length,
        }))}
      />
      <DataTable columns={columns} rows={rows} rowKey="userId" loading={loading && !data} error={error} emptyText={t('kyc.empty')} minWidth={820} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
      {openUserId !== null && (
        <KycDrawer key={openUserId} userId={openUserId} onClose={() => setOpenUserId(null)} onReviewed={reload} />
      )}
    </PageStack>
  )
}

export default KycScreen
