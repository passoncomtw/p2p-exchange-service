import { useTranslation } from 'react-i18next'
import { MenuItem, Select } from '@mui/material'
import { tokens } from 'src/theme/tokens'

const AVAILABLE = 'USDT'
const UNAVAILABLE = ['ETH', 'TWD', 'HKD']

export const CurrencySelect = () => {
  const { t } = useTranslation()

  return (
    <Select size="small" value={AVAILABLE} inputProps={{ 'aria-label': t('common.currency') }} sx={{ height: 40, fontSize: 14, bgcolor: tokens.bgCard }}>
      <MenuItem value={AVAILABLE}>{AVAILABLE}</MenuItem>
      {UNAVAILABLE.map((currency) => (
        <MenuItem key={currency} value={currency} disabled>{t('common.currencyClosed', { currency })}</MenuItem>
      ))}
    </Select>
  )
}
