import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { auditLogsApi } from 'src/apis/auditLogs'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { MutedText, SecondaryText } from 'src/components/CellText'
import { formatDateTime } from 'src/utils/format'
import { AUDIT_SOURCES, describeLog } from './describeLog'

const PAGE_SIZE = 20
// 後端 offset 上限 10000
const MAX_OFFSET = 10000

const AuditLogScreen = () => {
  const { t } = useTranslation()
  const [source, setSource] = useState(AUDIT_SOURCES[0])
  const [page, setPage] = useState(1)

  const fetchLogs = useCallback(
    () => auditLogsApi.list({ source, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [source, page],
  )
  const { data, loading, error } = useRequest(fetchLogs)
  const total = data?.total ?? 0
  // 切換來源後、新資料回來前，舊來源的資料不套用新來源的欄位
  const rows = data?.source === source ? data.list.map((log) => describeLog(source, log, t)) : undefined
  const hasNext = page * PAGE_SIZE < total && page * PAGE_SIZE <= MAX_OFFSET

  const changeSource = (next) => {
    setSource(next)
    setPage(1)
  }

  const columns = [
    { key: 'createdAt', label: t('audit.column.time'), mono: true, render: (r) => <MutedText>{formatDateTime(r.createdAt)}</MutedText> },
    { key: 'target', label: t('audit.column.target') },
    { key: 'action', label: t('audit.column.action') },
    { key: 'detail', label: t('audit.column.detail'), render: (r) => <SecondaryText>{r.detail}</SecondaryText> },
    { key: 'operator', label: t('audit.column.operator') },
  ]

  return (
    <PageStack>
      <FilterTabs
        label={t('audit.sourceTabsLabel')}
        value={source}
        onChange={changeSource}
        options={AUDIT_SOURCES.map((value) => ({ value, label: t(`audit.source.${value}`) }))}
      />
      <DataTable columns={columns} rows={rows} loading={!error && (loading || !rows)} error={error} emptyText={t('audit.empty')} minWidth={900} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
    </PageStack>
  )
}

export default AuditLogScreen
