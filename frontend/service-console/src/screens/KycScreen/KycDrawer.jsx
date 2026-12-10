import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogContentText, DialogTitle, Skeleton, TextField, Typography,
} from '@mui/material'
import { kycApi } from 'src/apis/kyc'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { DetailDrawer } from 'console-web/components/DetailDrawer'
import { InfoGrid } from 'console-web/components/InfoGrid'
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

const KycPhoto = ({ userId, side, label }) => {
  const { t } = useTranslation()
  const fetchPhoto = useCallback(() => kycApi.photo(userId, side), [userId, side])
  const { data, loading, errorMessage } = useKycResource(fetchPhoto)
  const src = photoDataUrl(data)

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px' }}>
      <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{label}</Typography>
      {loading && <Skeleton variant="rounded" height={140} />}
      {!loading && src && (
        <Box
          component="img"
          src={src}
          alt={label}
          sx={{ maxWidth: '100%', maxHeight: 280, objectFit: 'contain', alignSelf: 'flex-start', border: `1px solid ${tokens.borderDefault}`, borderRadius: `${radius.md}px` }}
        />
      )}
      {!loading && !src && <Alert severity="error">{errorMessage || t('kyc.photoUnavailable')}</Alert>}
    </Box>
  )
}

const ReviewLog = ({ reviews }) => {
  const { t } = useTranslation()
  if (!reviews?.length) return <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('kyc.noReviews')}</Typography>
  return (
    <Box component="ul" sx={{ m: 0, p: 0, listStyle: 'none', display: 'flex', flexDirection: 'column', gap: '8px' }}>
      {reviews.map((review) => (
        <Box component="li" key={`${review.createdAt}-${review.operatorId}-${review.action}`} sx={{ fontSize: 13, p: '10px 12px', bgcolor: tokens.bgPage, borderRadius: `${radius.md}px` }}>
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px', alignItems: 'center' }}>
            <StatusChip tone={review.action === 'approve' ? 'success' : 'danger'} label={t(`kyc.reviewAction.${review.action}`, review.action)} />
            <span>{review.operatorUsername || `#${review.operatorId}`}</span>
            <Box component="span" sx={{ fontFamily: fontFamily.mono, color: tokens.textMuted }}>{formatDateTime(review.createdAt)}</Box>
          </Box>
          {review.reason && <Box sx={{ mt: '6px', wordBreak: 'break-word' }}>{t('kyc.reviewReason', { reason: review.reason })}</Box>}
        </Box>
      ))}
    </Box>
  )
}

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
        <Alert severity="warning">{t('kyc.demoWarning')}</Alert>
        <InfoGrid
          items={[
            { label: t('kyc.column.name'), value: application.name },
            { label: t('kyc.idNo'), value: <Box component="span" sx={{ fontFamily: fontFamily.mono }}>{application.idNumber}</Box> },
            { label: t('kyc.column.username'), value: application.username },
            { label: t('kyc.column.phone'), value: application.phone || EMPTY },
            { label: t('kyc.column.submittedAt'), value: formatDateTime(application.submittedAt) },
          ]}
        />
        <KycPhoto userId={userId} side="front" label={t('kyc.idFront')} />
        <KycPhoto userId={userId} side="back" label={t('kyc.idBack')} />
        <Typography component="h3" sx={{ fontSize: 15, fontWeight: 500 }}>{t('kyc.reviews')}</Typography>
        <ReviewLog reviews={application.reviews} />
        {status === 'pending' && canOperate && (
          <>
            <TextField
              multiline
              rows={3}
              label={t('kyc.reasonLabel')}
              value={reason}
              error={reasonInvalid}
              helperText={reasonInvalid ? t('kyc.reasonRequired') : undefined}
              onChange={(e) => { setReason(e.target.value); setReasonInvalid(false) }}
            />
            <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px' }}>
              <Button variant="contained" sx={{ flex: '1 1 160px' }} disabled={busy} onClick={() => setConfirmingApprove(true)}>{t('kyc.approve')}</Button>
              <Button variant="outlined" color="error" sx={{ flex: '1 1 160px' }} disabled={busy} onClick={reject}>{t('kyc.reject')}</Button>
            </Box>
          </>
        )}
        {status === 'approved' && <Typography sx={{ fontSize: 14, color: tokens.textSecondary }}>{t('kyc.approvedResult')}</Typography>}
        {status === 'rejected' && (
          <Typography sx={{ fontSize: 14, color: tokens.textSecondary, wordBreak: 'break-word' }}>
            {t('kyc.rejectedResult', { reason: application.rejectReason })}
          </Typography>
        )}
      </>
    )
  }

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={t('kyc.detailTitle', { uid: userId })}
      status={application && <StatusChip tone={KYC_STATUS_TONE[application.status]} label={t(`kyc.status.${application.status}`, application.status)} />}
    >
      {renderBody()}
      {confirmingApprove && <ApproveDialog userId={userId} busy={busy} onCancel={() => setConfirmingApprove(false)} onConfirm={approve} />}
    </DetailDrawer>
  )
}
