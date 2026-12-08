import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, Button, Typography } from '@mui/material'
import { adminsApi } from 'src/apis/mock/admins'
import { useRequest } from 'src/hooks/useRequest'
import { DataTable } from 'src/components/DataTable'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { EMPTY } from 'src/utils/format'
import { tokens } from 'src/theme/tokens'
import { AdminFormDialog } from './AdminFormDialog'
import { PermissionTable } from './PermissionTable'

const AdminListScreen = () => {
  const { t } = useTranslation()
  const [creating, setCreating] = useState(false)
  const { data, loading, reload } = useRequest(adminsApi.list)

  const runAndReload = async (action) => {
    await action
    reload()
  }

  const columns = [
    { key: 'account', label: t('admin.column.account'), mono: true },
    { key: 'name', label: t('admin.column.name') },
    {
      key: 'role',
      label: t('admin.column.role'),
      render: (a) => <StatusChip tone={ADMIN_ROLE_TONE[a.role]} label={t(`admin.role.${a.role}`)} />,
    },
    {
      key: 'twoFactor',
      label: t('admin.column.twoFactor'),
      render: (a) => (
        <Box component="span" sx={{ color: a.twoFactor ? tokens.success : tokens.warning }}>
          {t(a.twoFactor ? 'admin.bound' : 'admin.unbound')}
        </Box>
      ),
    },
    { key: 'lastLogin', label: t('admin.column.lastLogin'), mono: true, render: (a) => a.lastLogin ?? EMPTY },
    {
      key: 'active',
      label: t('admin.column.status'),
      render: (a) => <StatusChip tone={a.active ? 'success' : 'neutral'} label={t(a.active ? 'admin.active' : 'admin.inactive')} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      render: (a) => !a.self && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="outlined" color="inherit" size="small" disabled={a.resetSent} onClick={() => runAndReload(adminsApi.resetPassword(a.account))}>
            {t(a.resetSent ? 'admin.resetSent' : 'admin.resetPassword')}
          </Button>
          <Button variant="outlined" color={a.active ? 'error' : 'inherit'} size="small" onClick={() => runAndReload(adminsApi.setActive(a.account, !a.active))}>
            {t(a.active ? 'admin.disable' : 'admin.enable')}
          </Button>
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <MockNotice />
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" onClick={() => setCreating(true)}>{t('admin.create')}</Button>
      </Box>
      <DataTable columns={columns} rows={data} rowKey="account" loading={loading && !data} />
      <Typography component="h2" sx={{ fontSize: 17, fontWeight: 600 }}>{t('admin.permissions')}</Typography>
      <PermissionTable />
      {creating && (
        <AdminFormDialog onClose={() => setCreating(false)} onCreated={() => { setCreating(false); reload() }} />
      )}
    </PageStack>
  )
}

export default AdminListScreen
