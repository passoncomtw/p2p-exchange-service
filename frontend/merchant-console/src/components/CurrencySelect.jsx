import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const AVAILABLE = 'USDT'
const UNAVAILABLE = ['ETH', 'TWD', 'HKD']

export const CurrencySelect = () => {
  const { t } = useTranslation()

  return (
    <Box
      component="select"
      aria-label={t('common.currency')}
      defaultValue={AVAILABLE}
      sx={{ height: 40, px: '10px', border: `1px solid ${tokens.borderStrong}`, borderRadius: '10px', fontFamily: 'inherit', fontSize: 14, bgcolor: tokens.bgCard, color: tokens.textPrimary }}
    >
      <option value={AVAILABLE}>{AVAILABLE}</option>
      {UNAVAILABLE.map((currency) => (
        <option key={currency} value={currency} disabled>{t('common.currencyClosed', { currency })}</option>
      ))}
    </Box>
  )
}
