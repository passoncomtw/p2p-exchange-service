import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Button, Paper, Skeleton, Typography } from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { useRequest } from 'console-web/hooks/useRequest'
import { Drawer, InfoPanel } from 'src/components/Drawer'
import { StatusChip } from 'src/components/StatusChip'
import { CHAIN_DEPOSIT_STATUS_TONE, CHAIN_WITHDRAWAL_STATUS_TONE, MERCHANT_STATUS_TONE } from 'src/constants/status'
import { formatDate, formatDateTime, formatUsdt } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'
import { canToggleStatus, toggleActionOf, useMerchantStatusToggle } from './useMerchantStatusToggle'
import { MerchantAccountActions } from './MerchantAccountActions'

const RECORD_KIND = {
  deposit: { tone: CHAIN_DEPOSIT_STATUS_TONE, sign: '+' },
  withdraw: { tone: CHAIN_WITHDRAWAL_STATUS_TONE, sign: '−' },
}

const toRecords = (detail) => [
  ...(detail.recentDeposits ?? []).map((d) => ({ ...d, kind: 'deposit', key: `D${d.id}` })),
  ...(detail.recentWithdrawals ?? []).map((w) => ({ ...w, kind: 'withdraw', key: `W${w.id}` })),
].sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt))

const Records = ({ detail }) => {
  const { t } = useTranslation()
  const records = toRecords(detail)

  if (records.length === 0) {
    return <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('merchant.noRecords')}</Typography>
  }

  return records.map((record) => (
    <Box key={record.key} sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '10px', py: '10px', borderBottom: `1px solid ${tokens.bgSubtle}`, fontSize: 14 }}>
      <Box sx={{ minWidth: 0 }}>
        <div>{t(`merchant.recordKind.${record.kind}`, { orderNo: record.orderNo })}</div>
        <Box sx={{ mt: '2px', fontSize: 12, color: tokens.textMuted, fontFamily: fontFamily.mono }}>{formatDateTime(record.createdAt)}</Box>
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
        <Box sx={{ fontWeight: 600, fontFamily: fontFamily.mono }}>{RECORD_KIND[record.kind].sign}{formatUsdt(record.amount)}</Box>
        <StatusChip
          tone={RECORD_KIND[record.kind].tone[record.status]}
          label={t(`merchant.recordStatus.${record.kind}.${record.status}`, { defaultValue: record.status })}
        />
      </Box>
    </Box>
  ))
}

const Stats = ({ stats }) => {
  const { t } = useTranslation()
  const items = [
    [t('merchant.stats.activeListings'), stats.activeListings],
    [t('merchant.stats.listingLocked'), formatUsdt(stats.lockedAmount)],
    [t('merchant.stats.activeOrders'), stats.matchedOrders + stats.paidOrders],
  ]
  return (
    <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', gap: '10px' }}>
      {items.map(([label, value]) => (
        <Paper key={label} variant="outlined" sx={{ p: '12px 14px', borderRadius: '12px', display: 'flex', flexDirection: 'column', gap: '4px' }}>
          <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
          <Typography sx={{ fontSize: 20, fontWeight: 600, fontFamily: fontFamily.mono, wordBreak: 'break-all' }}>{value}</Typography>
        </Paper>
      ))}
    </Box>
  )
}

export const MerchantDrawer = ({ merchantId, onClose, onChanged }) => {
  const { t } = useTranslation()
  const fetchDetail = useCallback(() => merchantsApi.detail(merchantId), [merchantId])
  const detail = useRequest(fetchDetail)
  const refresh = () => {
    detail.reload()
    onChanged()
  }
  const toggle = useMerchantStatusToggle(refresh)

  const merchant = detail.data

  const renderBody = () => {
    if (detail.error) return <Alert severity="error">{t('common.loadFailed')}</Alert>
    if (!merchant) return <Skeleton variant="rounded" height={240} />
    const action = toggleActionOf(merchant)
    return (
      <>
        <InfoPanel
          items={[
            { label: t('merchant.form.legalEntity'), value: merchant.legalEntity },
            { label: t('merchant.column.email'), value: merchant.loginEmail },
            { label: t('merchant.form.contactName'), value: merchant.contactName },
            { label: t('merchant.column.since'), value: <Box component="span" sx={{ fontFamily: fontFamily.mono }}>{formatDate(merchant.createdAt)}</Box> },
          ]}
        />
        <Stats stats={merchant.stats} />
        <Box component="section">
          <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500, mb: '10px' }}>{t('merchant.records')}</Typography>
          <Records detail={merchant} />
        </Box>
        <Box component="section">
          <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500, mb: '10px' }}>{t('merchant.account')}</Typography>
          <MerchantAccountActions merchant={merchant} onDone={refresh} />
          <Typography sx={{ mt: '8px', fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t('merchant.accountHint')}</Typography>
        </Box>
        {canToggleStatus(merchant) && (
          <Box sx={{ display: 'flex', pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}` }}>
            <Button
              fullWidth
              variant="outlined"
              color={action === 'suspend' ? 'error' : 'inherit'}
              sx={{ minHeight: 46, fontSize: 14 }}
              disabled={toggle.busy}
              onClick={() => toggle.run(merchant)}
            >
              {t(`merchant.action.${action}`)}
            </Button>
          </Box>
        )}
        <Typography sx={{ fontSize: 12, lineHeight: 1.6, color: tokens.textMuted }}>{t('merchant.banHint')}</Typography>
      </>
    )
  }

  return (
    <Drawer
      open
      titleSx={{ fontSize: 20, fontWeight: 700 }}
      width={520}
      onClose={onClose}
      title={merchant?.name ?? t('merchant.detail.title')}
      status={merchant && <StatusChip tone={MERCHANT_STATUS_TONE[merchant.status]} label={t(`merchant.status.${merchant.status}`, { defaultValue: merchant.status })} />}
    >
      {renderBody()}
    </Drawer>
  )
}
