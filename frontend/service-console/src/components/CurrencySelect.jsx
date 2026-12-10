import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Typography } from '@mui/material'
import { tokens, radius, fontFamily } from 'src/theme/tokens'

const AVAILABLE = 'USDT'
const UNAVAILABLE = ['ETH', 'TWD', 'HKD']

const selectSx = {
  height: 40,
  px: '10px',
  border: `1px solid ${tokens.borderStrong}`,
  borderRadius: `${radius.md}px`,
  fontFamily: fontFamily.sans,
  fontSize: 14,
  bgcolor: tokens.bgCard,
  color: tokens.textPrimary,
}

export const CurrencySelect = () => {
  const { t } = useTranslation()
  const id = useId()

  return (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
      <Typography component="label" htmlFor={id} sx={{ fontSize: 14, fontWeight: 500 }}>{t('common.currency')}</Typography>
      <Box component="select" id={id} defaultValue={AVAILABLE} sx={selectSx}>
        <option value={AVAILABLE}>{AVAILABLE}</option>
        {UNAVAILABLE.map((currency) => (
          <option key={currency} value={currency} disabled>{t('common.currencyClosed', { currency })}</option>
        ))}
      </Box>
    </Box>
  )
}
