import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@mui/material'
import { kycApi } from 'src/apis/mock/kyc'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { FilterTabs } from 'src/components/FilterTabs'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { KYC_STATUS_TONE } from 'src/constants/status'
import { KycDrawer } from './KycDrawer'

const TABS = ['review', 'passed', 'rejected']

const KycScreen = () => {
  const { t } = useTranslation()
  const [tab, setTab] = useState('review')
  const [openUid, setOpenUid] = useState(null)
  const { data, loading, reload } = useRequest(kycApi.list)
  const applications = data ?? []
  const inTab = (value) => applications.filter((k) => k.status === value)
  const opened = applications.find((k) => k.uid === openUid)

  const review = async (uid, status, reason) => {
    await kycApi.review(uid, status, reason)
    reload()
  }

  const columns = [
    { key: 'uid', label: 'UID', mono: true },
    { key: 'phone', label: t('kyc.column.phone'), mono: true },
    { key: 'name', label: t('kyc.column.name') },
    { key: 'time', label: t('kyc.column.submittedAt'), mono: true },
    {
      key: 'status',
      label: t('kyc.column.status'),
      render: (k) => <StatusChip tone={KYC_STATUS_TONE[k.status]} label={t(`kyc.status.${k.status}`)} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (k) => <Button variant="outlined" color="inherit" size="small" onClick={() => setOpenUid(k.uid)}>{t('common.view')}</Button>,
    },
  ]

  return (
    <PageStack>
      <MockNotice />
      <FilterTabs
        label={t('kyc.column.status')}
        value={tab}
        onChange={setTab}
        options={TABS.map((value) => ({ value, label: t(`kyc.status.${value}`), count: inTab(value).length }))}
      />
      <DataTable columns={columns} rows={inTab(tab)} rowKey="uid" loading={loading && !data} emptyText={t('kyc.empty')} />
      {opened && <KycDrawer key={opened.uid} application={opened} onClose={() => setOpenUid(null)} onReview={review} />}
    </PageStack>
  )
}

export default KycScreen
