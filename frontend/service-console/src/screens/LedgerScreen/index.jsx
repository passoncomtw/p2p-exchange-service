import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, MenuItem, TextField } from '@mui/material'
import { ledgersApi } from 'src/apis/ledgers'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { ViewOnlyNotice } from 'src/components/ViewOnlyNotice'
import { PageStack } from 'console-web/components/PageStack'
import { Pager } from 'src/components/Pager'
import { EMPTY, formatDateTime, formatUsdt } from 'src/utils/format'
import { fontFamily } from 'src/theme/tokens'

const PAGE_SIZE = 20
const REF_MAX_LENGTH = 30

// 與後端 wallet_ledgers.type 一致；信用卡充值三種流水排在一起
const LEDGER_TYPES = [
  'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release',
  'crypto_deposit', 'crypto_withdraw', 'fee_deduct',
  'freeze', 'unfreeze', 'transfer_out', 'transfer_in',
  'deposit', 'withdraw', 'fiat_deposit', 'fiat_withdraw',
]

// 帶正負號的金額（字串，避免浮點誤差）
const formatSigned = (amount) => (amount.startsWith('-') ? `−${formatUsdt(amount.slice(1))}` : `+${formatUsdt(amount)}`)

const LedgerScreen = () => {
  const { t } = useTranslation()
  const [type, setType] = useState('')
  const [refInput, setRefInput] = useState('')
  const [query, setQuery] = useState({ ref: '', page: 1 })

  const fetchLedgers = useCallback(
    () => ledgersApi.list({ type, ref: query.ref, limit: PAGE_SIZE, offset: (query.page - 1) * PAGE_SIZE }),
    [type, query],
  )
  const { data, loading, error } = useRequest(fetchLedgers)
  const total = data?.total ?? 0

  const submitSearch = (event) => {
    event.preventDefault()
    setQuery({ ref: refInput.trim(), page: 1 })
  }

  const balance = (row, value) => `${value} ${t(`ledger.balanceKind.${row.balanceKind}`)}`

  const columns = [
    { key: 'createdAt', label: t('ledger.column.time'), mono: true, render: (g) => formatDateTime(g.createdAt) },
    { key: 'ownerName', label: t('ledger.column.user') },
    { key: 'type', label: t('ledger.column.type'), render: (g) => t(`ledger.type.${g.type}`, { defaultValue: g.type }) },
    { key: 'amount', label: t('ledger.column.amount'), align: 'right', mono: true, render: (g) => balance(g, formatSigned(g.amount)) },
    { key: 'balanceAfter', label: t('ledger.column.balanceAfter'), align: 'right', mono: true, render: (g) => balance(g, formatUsdt(g.balanceAfter)) },
    {
      key: 'ref',
      label: t('ledger.column.ref'),
      mono: true,
      render: (g) => (g.ref ? `${g.ref}（${t(`ledger.refKind.${g.refKind}`)}）` : EMPTY),
    },
  ]

  return (
    <PageStack>
      <ViewOnlyNotice module="ledger" />
      <form onSubmit={submitSearch} style={{ display: 'flex', flexWrap: 'wrap', gap: '12px', alignItems: 'center' }}>
        <TextField
          select
          size="small"
          label={t('ledger.column.type')}
          value={type}
          onChange={(e) => { setType(e.target.value); setQuery((prev) => ({ ...prev, page: 1 })) }}
          sx={{ width: 260 }}
        >
          <MenuItem value="">{t('common.all')}</MenuItem>
          {LEDGER_TYPES.map((value) => (
            <MenuItem key={value} value={value}>
              {t('ledger.typeWithCount', { type: t(`ledger.type.${value}`), count: data?.counts?.[value] ?? 0 })}
            </MenuItem>
          ))}
        </TextField>
        <TextField
          size="small"
          label={t('ledger.search')}
          value={refInput}
          onChange={(e) => setRefInput(e.target.value)}
          slotProps={{ htmlInput: { maxLength: REF_MAX_LENGTH } }}
          sx={{ width: 300, '& input': { fontFamily: fontFamily.mono } }}
        />
        <Button type="submit" variant="outlined" color="inherit">{t('ledger.searchSubmit')}</Button>
      </form>
      <DataTable columns={columns} rows={data?.list} loading={loading} error={error} emptyText={t('ledger.empty')} />
      <Pager
        page={query.page}
        hasNext={query.page * PAGE_SIZE < total}
        onChange={(page) => setQuery({ ...query, page })}
        summary={t('ledger.summary', {
          from: total ? (query.page - 1) * PAGE_SIZE + 1 : 0,
          to: Math.min(query.page * PAGE_SIZE, total),
          total,
          size: PAGE_SIZE,
        })}
      />
    </PageStack>
  )
}

export default LedgerScreen
