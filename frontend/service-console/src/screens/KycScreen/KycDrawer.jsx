import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Alert, Box, Button, TextField, Typography } from '@mui/material'
import { DetailDrawer } from 'src/components/DetailDrawer'
import { InfoGrid } from 'src/components/InfoGrid'
import { StatusChip } from 'src/components/StatusChip'
import { KYC_STATUS_TONE } from 'src/constants/status'
import { tokens, radius } from 'src/theme/tokens'

const PhotoPlaceholder = ({ label }) => (
  <Box sx={{ height: 140, border: `1.5px dashed ${tokens.textDisabled}`, borderRadius: `${radius.md}px`, display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 13, color: tokens.textMuted }}>
    {label}
  </Box>
)

export const KycDrawer = ({ application, onClose, onReview }) => {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')
  const [reasonMissing, setReasonMissing] = useState(false)
  const { uid, name, idNo, phone, time, status } = application

  const reject = () => {
    if (!reason.trim()) {
      setReasonMissing(true)
      return
    }
    onReview(uid, 'rejected', reason.trim())
  }

  return (
    <DetailDrawer
      open
      onClose={onClose}
      title={t('kyc.detailTitle', { uid })}
      status={<StatusChip tone={KYC_STATUS_TONE[status]} label={t(`kyc.status.${status}`)} />}
    >
      <InfoGrid
        items={[
          { label: t('kyc.column.name'), value: name },
          { label: t('kyc.idNo'), value: idNo },
          { label: t('kyc.column.phone'), value: phone },
          { label: t('kyc.column.submittedAt'), value: time },
        ]}
      />
      <PhotoPlaceholder label={t('kyc.idFront')} />
      <PhotoPlaceholder label={t('kyc.idBack')} />
      <Alert severity="warning">{t('kyc.demoWarning')}</Alert>
      {status === 'review' ? (
        <>
          <TextField
            multiline
            rows={3}
            label={t('kyc.reasonLabel')}
            value={reason}
            error={reasonMissing}
            helperText={reasonMissing ? t('kyc.reasonRequired') : undefined}
            onChange={(e) => { setReason(e.target.value); setReasonMissing(false) }}
          />
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '10px' }}>
            <Button variant="contained" sx={{ flex: '1 1 160px' }} onClick={() => onReview(uid, 'passed')}>{t('kyc.approve')}</Button>
            <Button variant="outlined" color="error" sx={{ flex: '1 1 160px' }} onClick={reject}>{t('kyc.reject')}</Button>
          </Box>
        </>
      ) : (
        <Typography sx={{ fontSize: 14, color: tokens.textSecondary }}>
          {status === 'passed' ? t('kyc.passedResult') : t('kyc.rejectedResult', { reason: application.reason })}
        </Typography>
      )}
    </DetailDrawer>
  )
}
