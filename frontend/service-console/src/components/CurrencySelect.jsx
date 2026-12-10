import { useTranslation } from 'react-i18next'
import { MenuItem, TextField } from '@mui/material'

const AVAILABLE = 'USDT'
const UNAVAILABLE = ['ETH', 'TWD', 'HKD']

export const CurrencySelect = () => {
  const { t } = useTranslation()

  return (
    <TextField select size="small" label={t('common.currency')} value={AVAILABLE} sx={{ width: 200 }}>
      <MenuItem value={AVAILABLE}>{AVAILABLE}</MenuItem>
      {UNAVAILABLE.map((currency) => (
        <MenuItem key={currency} value={currency} disabled>{t('common.currencyClosed', { currency })}</MenuItem>
      ))}
    </TextField>
  )
}
