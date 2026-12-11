import { useState, useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { Box, Button, InputAdornment, OutlinedInput } from '@mui/material'
import { Search as SearchIcon } from '@mui/icons-material'
import { ordersApi } from 'src/apis/orders'
import { useBackendWebSocket } from 'src/hooks/useBackendWebSocket'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { FilterTabs } from 'src/components/FilterTabs'
import { Pager } from 'src/components/Pager'
import { StatusChip } from 'src/components/StatusChip'
import { MutedText, SecondaryText, SmallText, StrongText } from 'src/components/CellText'
import { LISTING_SIDE_TONE, ORDER_STATUS_TONE } from 'src/constants/status'
import { tokens } from 'src/theme/tokens'
import { fetchAll, paginate } from 'src/utils/fetchAll'
import { formatDateTime, formatTwd, formatUsdt } from 'src/utils/format'
import { ALL, inSide, inTab, matchesKeyword, SIDES, TABS } from './filters'
import { OrderDetail } from './OrderDetail'
import { toOrderView } from './toOrderView'

const PAGE_SIZE = 20

const fetchOrders = async () => (await fetchAll(ordersApi.list)).list.map(toOrderView)

const SearchBox = ({ value, onChange }) => {
  const { t } = useTranslation()
  return (
    <OutlinedInput
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={t('order.searchPlaceholder')}
      inputProps={{ 'aria-label': t('order.search') }}
      startAdornment={<InputAdornment position="start"><SearchIcon sx={{ fontSize: 18, color: tokens.textMuted }} /></InputAdornment>}
      sx={{ height: 42, flex: '0 1 300px', minWidth: 0, fontSize: 14, pl: '12px' }}
    />
  )
}

const OrderListScreen = () => {
  const { t } = useTranslation()
  // 分頁放在網址，總覽的異常區可直接連到放行逾時
  const [searchParams, setSearchParams] = useSearchParams()
  const requestedTab = searchParams.get('tab')
  const tab = TABS.includes(requestedTab) ? requestedTab : ALL
  const [side, setSide] = useState(ALL)
  const [keyword, setKeyword] = useState('')
  const [page, setPage] = useState(1)
  const [selected, setSelected] = useState(null)

  const { data, loading, error, reload } = useRequest(fetchOrders)
  const orders = data ?? []
  const sideOrders = orders.filter((order) => inSide(order, side))
  const visible = sideOrders.filter((order) => inTab(order, tab) && matchesKeyword(order, keyword))
  const { rows, hasNext } = paginate(visible, page, PAGE_SIZE)

  useBackendWebSocket(useCallback((msg) => {
    if (msg.type === 'order.status.changed') reload()
  }, [reload]))

  const changeFilter = (setFilter) => (next) => {
    setFilter(next)
    setPage(1)
  }
  const changeTab = changeFilter((next) => setSearchParams(next === ALL ? {} : { tab: next }))

  const columns = [
    { key: 'orderNo', label: t('order.column.orderNo'), mono: true, render: (o) => <SmallText>{o.orderNo}</SmallText> },
    {
      key: 'side',
      label: t('order.column.side'),
      render: (o) => <StatusChip tone={LISTING_SIDE_TONE[o.side]} label={t(`listing.side.${o.side}`)} />,
    },
    { key: 'merchant', label: t('order.column.merchant') },
    { key: 'user', label: t('order.column.user'), mono: true },
    { key: 'fiatAmount', label: t('order.column.fiatAmount'), align: 'right', mono: true, render: (o) => formatTwd(o.fiatAmount) },
    { key: 'cryptoAmount', label: t('order.column.cryptoAmount'), align: 'right', mono: true, render: (o) => <StrongText>{formatUsdt(o.cryptoAmount)}</StrongText> },
    { key: 'flow', label: t('order.column.flow'), render: (o) => <SecondaryText>{t(`order.flow.${o.flow}`)}</SecondaryText> },
    {
      key: 'status',
      label: t('order.column.status'),
      render: (o) => <StatusChip tone={ORDER_STATUS_TONE[o.displayStatus]} label={t(`order.status.${o.displayStatus}`, o.displayStatus)} />,
    },
    { key: 'createdAt', label: t('order.column.createdAt'), mono: true, render: (o) => <MutedText>{formatDateTime(o.createdAt)}</MutedText> },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (o) => (
        <Button variant="outlined" color="inherit" size="small" sx={{ px: '14px' }} onClick={() => setSelected(o)}>{t('common.view')}</Button>
      ),
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
        <FilterTabs
          label={t('order.statusTabsLabel')}
          value={tab}
          onChange={changeTab}
          options={TABS.map((value) => ({
            value,
            label: value === ALL ? t('common.all') : t(`order.tab.${value}`),
            count: sideOrders.filter((order) => inTab(order, value)).length,
          }))}
        />
        <SearchBox value={keyword} onChange={changeFilter(setKeyword)} />
      </Box>
      <FilterTabs
        label={t('order.sideTabsLabel')}
        value={side}
        onChange={changeFilter(setSide)}
        options={SIDES.map((value) => ({
          value,
          label: value === ALL ? t('listing.allSides') : t(`listing.side.${value}`),
          count: orders.filter((order) => inSide(order, value)).length,
        }))}
      />
      <DataTable columns={columns} rows={rows} loading={loading && !data} error={error} minWidth={1100} />
      <Pager page={page} hasNext={hasNext} onChange={setPage} />
      {selected && <OrderDetail row={selected} onClose={() => setSelected(null)} onChanged={reload} />}
    </PageStack>
  )
}

export default OrderListScreen
