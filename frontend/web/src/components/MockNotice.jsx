import { useTranslation } from 'react-i18next'
import { Alert } from '@mui/material'

export const MockNotice = ({ messageKey = 'common.mockNotice' }) => {
  const { t } = useTranslation()
  return <Alert severity="info">{t(messageKey)}</Alert>
}
