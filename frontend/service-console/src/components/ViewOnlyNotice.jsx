import { useTranslation } from 'react-i18next'
import { Alert } from '@mui/material'
import { usePermission } from 'src/hooks/usePermission'
import { LEVEL } from 'src/utils/permissions'

export const ViewOnlyNotice = ({ module }) => {
  const { t } = useTranslation()
  if (usePermission(module) !== LEVEL.view) return null
  return <Alert severity="info">{t('common.viewOnly')}</Alert>
}
