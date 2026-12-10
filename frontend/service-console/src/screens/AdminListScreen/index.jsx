import { useState } from 'react'
import { useDispatch, useSelector } from 'react-redux'
import { useTranslation } from 'react-i18next'
import {
  Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Typography,
} from '@mui/material'
import { adminsApi } from 'src/apis/admins'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { DataTable } from 'console-web/components/DataTable'
import { StatusChip } from 'src/components/StatusChip'
import { ADMIN_ROLE_TONE } from 'src/constants/status'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { MonoText, MutedText } from 'src/components/CellText'
import { bodyPaddingSx } from 'src/theme/tableSx'
import { EMPTY, formatDateTime } from 'src/utils/format'
import { AdminFormDialog } from './AdminFormDialog'
import { PermissionTable } from './PermissionTable'
import { TemporaryPasswordDialog } from 'src/components/TemporaryPasswordDialog'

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
  const [resetIds, setResetIds] = useState([])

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

  const confirmPending = async () => {
    const { action, admin } = pending
    setPending(null)
    if (action === 'resetPassword') {
      const result = await run(admin, () => adminsApi.resetPassword(admin.id))
      if (result) {
        setIssuedPassword(result)
        setResetIds((ids) => [...ids, admin.id])
      }
      return
    }
    const { status, successKey } = STATUS_ACTIONS[action]
    run(admin, () => adminsApi.update(admin.id, { status }), successKey)
  }

  const columns = [
    { key: 'username', label: t('admin.column.account'), mono: true, render: (a) => <MonoText>{a.username}</MonoText> },
    { key: 'name', label: t('admin.column.name') },
    {
      key: 'role',
      label: t('admin.column.role'),
      // 依設計稿不在列表變更角色
      render: (a) => <StatusChip tone={ADMIN_ROLE_TONE[a.role]} label={t(`admin.role.${a.role}`)} />,
    },
    // 列表端點沒有二次驗證狀態
    { key: 'twoFactor', label: t('admin.column.twoFactor'), render: () => EMPTY },
    { key: 'lastLoginAt', label: t('admin.column.lastLogin'), mono: true, render: (a) => <MutedText>{formatDateTime(a.lastLoginAt)}</MutedText> },
    {
      key: 'status',
      label: t('admin.column.status'),
      render: (a) => <StatusChip tone={a.status === ACTIVE ? 'success' : 'neutral'} label={t(a.status === ACTIVE ? 'admin.active' : 'admin.inactive')} />,
    },
    {
      key: 'action',
      label: t('common.action'),
      align: 'right',
      // 自己的帳號不提供操作：改密碼走「我的」頁，後端也拒絕停用自己
      render: (a) => a.id !== selfId && (
        <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '8px' }}>
          <Button variant="outlined" color="inherit" size="small" disabled={busyId === a.id} onClick={() => setPending({ action: 'resetPassword', admin: a })}>
            {t(resetIds.includes(a.id) ? 'admin.resetDone' : 'admin.resetPassword')}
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
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" sx={{ px: '20px' }} onClick={() => setCreating(true)}>{t('admin.create')}</Button>
      </Box>
      <Box sx={bodyPaddingSx('13px')}>
        <DataTable columns={columns} rows={data} loading={loading && !data} error={error} minWidth={900} />
      </Box>
      <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
        <Typography component="h2" sx={{ fontSize: 17, fontWeight: 600 }}>{t('admin.permissions')}</Typography>
        <PermissionTable />
      </Box>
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
    </Box>
  )
}

export default AdminListScreen
