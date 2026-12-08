import { useCallback } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Button, Paper, Typography } from '@mui/material'
import { merchantsApi } from 'src/apis/mock/merchants'
import { useRequest } from 'src/hooks/useRequest'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { InfoGrid } from 'src/components/InfoGrid'
import { StatusChip } from 'src/components/StatusChip'
import { DEPOSIT_STATUS_TONE, MERCHANT_STATUS_TONE, WITHDRAWAL_STATUS_TONE } from 'src/constants/status'
import { formatSignedUsdt, formatUsdt } from 'src/utils/format'
import { tokens, fontFamily } from 'src/theme/tokens'

const RECORD_STATUS = {
  withdraw: { tone: WITHDRAWAL_STATUS_TONE, key: 'wallet.withdrawalStatus' },
  deposit: { tone: DEPOSIT_STATUS_TONE, key: 'wallet.depositStatus' },
}

const Records = ({ merchantId }) => {
  const { t } = useTranslation()
  const fetchRecords = useCallback(() => merchantsApi.records(merchantId), [merchantId])
  const { data } = useRequest(fetchRecords)

  if (data?.length === 0) {
    return <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('merchant.noRecords')}</Typography>
  }

  return data?.map((record) => (
    <Box key={record.id} sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '10px', py: '10px', borderBottom: `1px solid ${tokens.bgSubtle}`, fontSize: 14 }}>
      <Box>
        <div>{t(`wallet.method.${record.kind}`)} {record.id}</div>
        <Box sx={{ fontSize: 12, color: tokens.textMuted }}>{record.time}</Box>
      </Box>
      <Box sx={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
        <Box sx={{ fontWeight: 600, fontFamily: fontFamily.mono }}>{formatSignedUsdt(record.amount)}</Box>
        <StatusChip tone={RECORD_STATUS[record.kind].tone[record.status]} label={t(`${RECORD_STATUS[record.kind].key}.${record.status}`)} />
      </Box>
    </Box>
  )) ?? null
}

export const MerchantDrawer = ({ merchant, onClose, onToggle }) => {
  const { t } = useTranslation()
  if (!merchant) return null

  const stats = [
    { label: t('merchant.column.listings'), value: merchant.listings },
    { label: t('merchant.lockedByListings'), value: formatUsdt(merchant.locked) },
    { label: t('merchant.activeOrders'), value: merchant.activeOrders },
  ]

  return (
    <DetailDrawer
      open
      width={520}
      onClose={onClose}
      title={merchant.name}
      status={<StatusChip tone={MERCHANT_STATUS_TONE[merchant.status]} label={t(`merchant.status.${merchant.status}`)} />}
    >
      <InfoGrid
        items={[
          { label: t('merchant.form.entity'), value: merchant.entity },
          { label: t('merchant.column.email'), value: merchant.email },
          { label: t('merchant.form.contact'), value: merchant.contact },
          { label: t('merchant.column.since'), value: merchant.since },
        ]}
      />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', gap: '10px' }}>
        {stats.map(({ label, value }) => (
          <Paper key={label} variant="outlined" sx={{ p: '12px 14px' }}>
            <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
            <Typography sx={{ fontSize: 20, fontWeight: 600, fontFamily: fontFamily.mono, wordBreak: 'break-all' }}>{value}</Typography>
          </Paper>
        ))}
      </Box>
      <Box component="section">
        <Typography component="h3" sx={{ fontSize: 15, fontWeight: 600 }}>{t('merchant.records')}</Typography>
        <Records merchantId={merchant.id} />
      </Box>
      {merchant.status !== 'pending' && (
        <Button variant="outlined" color={merchant.status === 'banned' ? 'inherit' : 'error'} onClick={() => onToggle(merchant)}>
          {t(merchant.status === 'banned' ? 'merchant.unban' : 'merchant.ban')}
        </Button>
      )}
      <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{t('merchant.banHint')}</Typography>
    </DetailDrawer>
  )
}
