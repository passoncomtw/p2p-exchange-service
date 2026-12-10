import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { tokens } from 'src/theme/tokens'
import { PERMISSIONS, ROLES } from './roles'

const LEVEL_COLOR = { full: tokens.success, view: tokens.textSecondary, none: tokens.textDisabled }

const ROWS = PERMISSIONS.map(([page, ...levels]) => ({
  page,
  ...Object.fromEntries(ROLES.map((role, index) => [role, levels[index]])),
}))

export const PermissionTable = () => {
  const { t } = useTranslation()

  const columns = [
    { key: 'page', label: t('admin.page'), render: (row) => t(`admin.permissionPage.${row.page}`) },
    ...ROLES.map((role) => ({
      key: role,
      label: t(`admin.role.${role}`),
      render: (row) => <Box component="span" sx={{ color: LEVEL_COLOR[row[role]] }}>{t(`admin.level.${row[role]}`)}</Box>,
    })),
  ]

  return <DataTable columns={columns} rows={ROWS} rowKey="page" />
}
