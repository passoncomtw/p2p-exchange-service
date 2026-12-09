import { useTranslation } from 'react-i18next'
import { Alert } from '@mui/material'
import { usePermission } from 'src/hooks/usePermission'
import { LEVEL } from 'src/utils/permissions'

// 角色對模組無權限時不渲染頁面（直接輸入網址也一樣）
export const RequirePermission = ({ module, children }) => {
  const { t } = useTranslation()
  const level = usePermission(module)
  if (level === LEVEL.none) return <Alert severity="warning">{t('common.noPermissionPage')}</Alert>
  return children
}
