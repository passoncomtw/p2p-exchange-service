import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import {
  Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, MenuItem, TextField, Typography,
} from '@mui/material'
import { adminsApi } from 'src/apis/admins'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { PageStack } from 'console-web/components/PageStack'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { formatDateTime } from 'src/utils/format'
import { AdminFormDialog } from './AdminFormDialog'
import { PermissionTable } from './PermissionTable'
import { TemporaryPasswordDialog } from 'src/components/TemporaryPasswordDialog'
import { ROLES } from './roles'

const ACTIVE = 'active'
const DISABLED = 'disabled'

const STATUS_ACTIONS = {
  disable: { status: DISABLED, successKey: 'admin.disabledNotice' },
  enable: { status: ACTIVE, successKey: 'admin.enabledNotice' },
}

// 需二次確認的操作：重設密碼、停用、啟用
const ConfirmDialog = ({ pending, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  if (!pending) return null
  const { action, admin } = pending
  return (
    <Dialog open onClose={onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t(`admin.confirm.${action}.title`)}</DialogTitle>
      <DialogContent>
        <DialogContentText>{t(`admin.confirm.${action}.body`, { username: admin.username })}</DialogContentText>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" color={action === 'disable' ? 'error' : 'primary'} onClick={onConfirm}>{t(`admin.${action}`)}</Button>
      </DialogActions>
    </Dialog>
  )
}

const AdminListScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const selfId = useSelector((state) => state.auth.adminId)
  const { data, loading, error, reload } = useRequest(adminsApi.list)
  const [creating, setCreating] = useState(false)
  const [pending, setPending] = useState(null)
  const [busyId, setBusyId] = useState(null)
  const [issuedPassword, setIssuedPassword] = useState(null)

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 後端錯誤（例如至少保留一位超級管理員）顯示後端訊息；401/403 由全域處理
  const run = async (admin, request, successKey) => {
    setBusyId(admin.id)
    try {
      const result = await request()
      if (successKey) notify('success', t(successKey, { username: admin.username }))
      return result
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
      return null
    } finally {
      setBusyId(null)
      reload()
    }
  }

  const changeRole = (admin, role) => {
    if (role === admin.role) return
    run(admin, () => adminsApi.update(admin.id, { role }), 'admin.roleChanged')
  }

  const confirmPending = async () => {
    const { action, admin } = pending
    setPending(null)
    if (action === 'resetPassword') {
      const result = await run(admin, () => adminsApi.resetPassword(admin.id))
      if (result) setIssuedPassword(result)
      return
    }
    const { status, successKey } = STATUS_ACTIONS[action]
    run(admin, () => adminsApi.update(admin.id, { status }), successKey)
  }

  const columns = [
    { key: 'username', label: t('admin.column.account'), mono: true },
    { key: 'name', label: t('admin.column.name') },
    {
      key: 'role',
      label: t('admin.column.role'),
      render: (a) => (a.id === selfId
        ? <StatusChip tone={ADMIN_ROLE_TONE[a.role]} label={t(`admin.role.${a.role}`)} />
        : (
          <TextField
            select
            size="small"
            value={a.role}
            disabled={busyId === a.id}
            onChange={(e) => changeRole(a, e.target.value)}
            slotProps={{ htmlInput: { 'aria-label': t('admin.changeRole', { username: a.username }) } }}
          >
            {ROLES.map((role) => <MenuItem key={role} value={role}>{t(`admin.role.${role}`)}</MenuItem>)}
          </TextField>
        )),
    },
    { key: 'lastLoginAt', label: t('admin.column.lastLogin'), mono: true, render: (a) => formatDateTime(a.lastLoginAt) },
    {
      key: 'status',
      label: t('admin.column.status'),
      render: (a) => (
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
          <StatusChip tone={a.status === ACTIVE ? 'success' : 'neutral'} label={t(a.status === ACTIVE ? 'admin.active' : 'admin.inactive')} />
          {a.mustChangePassword && <StatusChip tone="warning" label={t('admin.mustChangePassword')} />}
        </Box>
      ),
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      // 自己的帳號不提供操作：改密碼走「我的」頁，後端也拒絕停用或降級自己
      render: (a) => a.id !== selfId && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="outlined" color="inherit" size="small" disabled={busyId === a.id} onClick={() => setPending({ action: 'resetPassword', admin: a })}>
            {t('admin.resetPassword')}
          </Button>
          <Button
            variant="outlined"
            color={a.status === ACTIVE ? 'error' : 'inherit'}
            size="small"
            disabled={busyId === a.id}
            onClick={() => setPending({ action: a.status === ACTIVE ? 'disable' : 'enable', admin: a })}
          >
            {t(a.status === ACTIVE ? 'admin.disable' : 'admin.enable')}
          </Button>
        </Box>
      ),
    },
  ]

  return (
    <PageStack>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" onClick={() => setCreating(true)}>{t('admin.create')}</Button>
      </Box>
      <DataTable columns={columns} rows={data} loading={loading && !data} error={error} />
      <Typography component="h2" sx={{ fontSize: 17, fontWeight: 600 }}>{t('admin.permissions')}</Typography>
      <PermissionTable />
      {creating && (
        <AdminFormDialog
          onClose={() => setCreating(false)}
          onCreated={(result) => { setCreating(false); setIssuedPassword(result); reload() }}
        />
      )}
      <ConfirmDialog pending={pending} onCancel={() => setPending(null)} onConfirm={confirmPending} />
      {issuedPassword && (
        <TemporaryPasswordDialog
          username={issuedPassword.username}
          temporaryPassword={issuedPassword.temporaryPassword}
          onClose={() => setIssuedPassword(null)}
        />
      )}
    </PageStack>
  )
}

export default AdminListScreen
