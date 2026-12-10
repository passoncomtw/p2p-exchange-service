import { useTranslation } from 'react-i18next'
import { Box } from '@mui/material'
import { DataTable } from 'console-web/components/DataTable'
import { bodyPaddingSx } from 'src/theme/tableSx'
import { tokens } from 'src/theme/tokens'
import { PERMISSIONS, ROLES } from './roles'

const LEVEL_COLOR = { full: tokens.success, view: tokens.textSecondary, none: tokens.textDisabled }

// 稽核紀錄頁已移除，只為與後端權限表一致而保留在 PERMISSIONS，畫面不列出
const HIDDEN_PAGES = ['audit']

const ROWS = PERMISSIONS.filter(([page]) => !HIDDEN_PAGES.includes(page)).map(([page, ...levels]) => ({
  page,
  ...Object.fromEntries(ROLES.map((role, index) => [role, levels[index]])),
}))

export const PermissionTable = () => {
  const { t } = useTranslation()

  const columns = [
    { key: 'page', label: t('admin.page'), render: (row) => <Box component="span" sx={{ fontWeight: 500 }}>{t(`admin.permissionPage.${row.page}`)}</Box> },
    ...ROLES.map((role) => ({
      key: role,
      label: t(`admin.role.${role}`),
      render: (row) => <Box component="span" sx={{ color: LEVEL_COLOR[row[role]] }}>{t(`admin.level.${row[role]}`)}</Box>,
    })),
  ]

  return (
    <Box sx={bodyPaddingSx('12px')}>
      <DataTable columns={columns} rows={ROWS} rowKey="page" minWidth={720} />
    </Box>
  )
}
