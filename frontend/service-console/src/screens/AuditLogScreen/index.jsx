import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { auditLogsApi } from 'src/apis/auditLogs'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { tokens } from 'src/theme/tokens'
import { columnsFor, SOURCES } from './columns'

const PAGE_SIZE = 20
// 後端 offset 上限
const MAX_OFFSET = 10000

const AuditLogScreen = () => {
  const { t } = useTranslation()
  const [source, setSource] = useState(SOURCES[0])
  const [page, setPage] = useState(1)

  const fetchLogs = useCallback(
    () => auditLogsApi.list({ source, limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE }),
    [source, page],
  )
  const { data, loading, error } = useRequest(fetchLogs)
  // 切換來源後、新資料回來前，不以新欄位渲染舊來源的資料
  const stale = Boolean(data) && data.source !== source
  const total = stale ? 0 : data?.total ?? 0
  const nextOffset = page * PAGE_SIZE

  const changeSource = (next) => {
    setSource(next)
    setPage(1)
  }

  return (
    <PageStack>
      <FilterTabs
        label={t('auditLog.sourceTabsLabel')}
        value={source}
        onChange={changeSource}
        options={SOURCES.map((value) => ({ value, label: t(`auditLog.source.${value}`) }))}
      />
      {source === 'backend_login_logs' && (
        <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('auditLog.loginHint')}</Typography>
      )}
      <DataTable
        columns={columnsFor(source, t)}
        rows={stale ? undefined : data?.list}
        loading={loading || stale}
        error={error}
        emptyText={t('auditLog.empty')}
      />
      <Pager
        page={page}
        hasNext={nextOffset < total && nextOffset <= MAX_OFFSET}
        onChange={setPage}
        summary={t('auditLog.summary', { total, page })}
      />
    </PageStack>
  )
}

export default AuditLogScreen
