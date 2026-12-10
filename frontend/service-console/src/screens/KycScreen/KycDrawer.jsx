import { Fragment, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Skeleton, Typography,
} from '@mui/material'
import { kycApi } from 'src/apis/kyc'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { Drawer } from 'src/components/Drawer'
import { Field } from 'src/components/Field'
import { StatusChip } from 'src/components/StatusChip'
import { usePermission } from 'src/hooks/usePermission'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { KYC_STATUS_TONE } from 'src/constants/status'
import { LEVEL } from 'src/utils/permissions'
import { formatDateTime, EMPTY } from 'src/utils/format'
import { tokens, radius, fontFamily } from 'src/theme/tokens'
import { isValidRejectReason, photoDataUrl } from './review'

// 個資只保存在元件狀態，關閉抽屜即釋放；失敗時保留後端訊息（例如 503 功能未開放、404 查無資料）
const useKycResource = (fetcher) => {
  const { t } = useTranslation()
  const [state, setState] = useState({ data: null, loading: true, errorMessage: '' })

  const reload = useCallback(async () => {
    setState((prev) => ({ ...prev, loading: true }))
    try {
      setState({ data: await fetcher(), loading: false, errorMessage: '' })
    } catch (requestError) {
      setState({ data: null, loading: false, errorMessage: apiErrorMessage(requestError, t('common.loadFailed')) })
    }
  }, [fetcher, t])

  useEffect(() => {
    reload()
  }, [reload])

  return { ...state, reload }
}

const photoBoxSx = {
  height: 140,
  border: `1.5px dashed ${tokens.textDisabled}`,
  borderRadius: `${radius.md}px`,
  bgcolor: '#FBFBF9',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  overflow: 'hidden',
}

const KycPhoto = ({ userId, side, label }) => {
  const { t } = useTranslation()
  const fetchPhoto = useCallback(() => kycApi.photo(userId, side), [userId, side])
  const { data, loading, errorMessage } = useKycResource(fetchPhoto)
  const src = photoDataUrl(data)

  if (loading) return <Skeleton variant="rounded" height={140} sx={{ flexShrink: 0 }} />
  if (!src) return <Alert severity="error">{errorMessage || t('kyc.photoUnavailable')}</Alert>
  return (
    <Box sx={photoBoxSx}>
      <Box component="img" src={src} alt={label} sx={{ maxWidth: '100%', maxHeight: '100%', objectFit: 'contain' }} />
    </Box>
  )
}

const ApplicantInfo = ({ application }) => {
  const { t } = useTranslation()
  const mono = { fontFamily: fontFamily.mono }
  const rows = [
    [t('kyc.column.name'), application.name],
    [t('kyc.idNo'), application.idNumber, mono],
    [t('kyc.column.phone'), application.phone || EMPTY, mono],
    [t('kyc.column.submittedAt'), formatDateTime(application.submittedAt), mono],
  ]
  return (
    <Box sx={{ bgcolor: tokens.bgPage, borderRadius: '12px', p: '14px 16px', display: 'grid', gridTemplateColumns: '96px minmax(0, 1fr)', gap: '8px 12px', fontSize: 14, lineHeight: 1.5 }}>
      {rows.map(([label, value, valueSx]) => (
        <Fragment key={label}>
          <Box component="span" sx={{ color: tokens.textMuted }}>{label}</Box>
          <Box component="span" sx={{ wordBreak: 'break-word', ...valueSx }}>{value}</Box>
        </Fragment>
      ))}
    </Box>
  )
}

const resultSx = { pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}`, fontSize: 14, lineHeight: 1.6, color: tokens.textSecondary, wordBreak: 'break-word' }
const actionSx = { flex: '1 1 160px', minHeight: 46, fontSize: 14 }

const ApproveDialog = ({ userId, busy, onCancel, onConfirm }) => {
  const { t } = useTranslation()
  return (
    <Dialog open onClose={onCancel} fullWidth maxWidth="xs">
      <DialogTitle>{t('kyc.approveConfirm.title')}</DialogTitle>
      <DialogContent>
        <DialogContentText>{t('kyc.approveConfirm.body', { uid: userId })}</DialogContentText>
      </DialogContent>
      <DialogActions>
        <Button color="inherit" onClick={onCancel}>{t('common.cancel')}</Button>
        <Button variant="contained" disabled={busy} onClick={onConfirm}>{t('kyc.approve')}</Button>
      </DialogActions>
    </Dialog>
  )
}

export const KycDrawer = ({ userId, onClose, onReviewed }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const canOperate = usePermission('kyc') === LEVEL.full
  const fetchDetail = useCallback(() => kycApi.detail(userId), [userId])
  const detail = useKycResource(fetchDetail)
  const [reason, setReason] = useState('')
  const [reasonInvalid, setReasonInvalid] = useState(false)
  const [confirmingApprove, setConfirmingApprove] = useState(false)
  const [busy, setBusy] = useState(false)

  const notify = (type, message) => dispatch(pushNotification({ type, message }))

  // 後端錯誤（例如他人已先審核的 409）顯示後端訊息；401/403 由全域處理。結束後一律以最新狀態重新查詢
  const submitReview = async (request, successMessage) => {
    setBusy(true)
    try {
      await request()
      notify('success', successMessage)
      setReason('')
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) notify('error', apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setBusy(false)
      setConfirmingApprove(false)
      detail.reload()
      onReviewed()
    }
  }

  const approve = () => submitReview(() => kycApi.approve(userId), t('kyc.approvedNotice', { uid: userId }))

  const reject = () => {
    if (!isValidRejectReason(reason)) {
      setReasonInvalid(true)
      return
    }
    submitReview(() => kycApi.reject(userId, reason.trim()), t('kyc.rejectedNotice', { uid: userId }))
  }

  const application = detail.data
  const renderBody = () => {
    if (!application) {
      return detail.loading
        ? <Skeleton variant="rounded" height={160} />
        : <Alert severity="error">{detail.errorMessage}</Alert>
    }
    const { status } = application
    return (
      <>
        <ApplicantInfo application={application} />
        <KycPhoto userId={userId} side="front" label={t('kyc.idFront')} />
        <KycPhoto userId={userId} side="back" label={t('kyc.idBack')} />
        <Typography sx={{ p: '12px 14px', bgcolor: tokens.dangerBg, borderRadius: `${radius.md}px`, fontSize: 13, lineHeight: 1.6, color: tokens.dangerDeep }}>
          {t('kyc.demoWarning')}
        </Typography>
        {status === 'pending' && canOperate && (
          <Box component="section" sx={{ display: 'flex', flexDirection: 'column', gap: '10px', pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}` }}>
            <Field
              multiline
              rows={3}
              label={t('kyc.reasonLabel')}
              labelSx={{ fontSize: 13 }}
              value={reason}
              inputProps={{ 'aria-invalid': reasonInvalid }}
              onChange={(e) => { setReason(e.target.value); setReasonInvalid(false) }}
            />
            {reasonInvalid && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t('kyc.reasonRequired')}</Typography>}
            <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px' }}>
              <Button variant="contained" sx={actionSx} disabled={busy} onClick={() => setConfirmingApprove(true)}>{t('kyc.approve')}</Button>
              <Button variant="outlined" color="error" sx={actionSx} disabled={busy} onClick={reject}>{t('kyc.reject')}</Button>
            </Box>
          </Box>
        )}
        {status === 'approved' && <Typography sx={resultSx}>{t('kyc.approvedResult')}</Typography>}
        {status === 'rejected' && <Typography sx={resultSx}>{t('kyc.rejectedResult', { reason: application.rejectReason })}</Typography>}
      </>
    )
  }

  return (
    <Drawer
      open
      closeIcon={<span aria-hidden="true">×</span>}
      closeSx={{ fontSize: 22 }}
      onClose={onClose}
      title={t('kyc.detailTitle', { uid: userId })}
      status={application && <StatusChip tone={KYC_STATUS_TONE[application.status]} label={t(`kyc.status.${application.status}`, application.status)} />}
    >
      {renderBody()}
      {confirmingApprove && <ApproveDialog userId={userId} busy={busy} onCancel={() => setConfirmingApprove(false)} onConfirm={approve} />}
    </Drawer>
  )
}
