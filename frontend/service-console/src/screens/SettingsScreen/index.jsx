import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Alert, Box, Button, Skeleton, TextField, Typography } from '@mui/material'
import { settingsApi } from 'src/apis/settings'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { SETTINGS_RULES, toSettingsPayload, validateSettings } from 'src/utils/validators'
import { formatDateTime } from 'src/utils/format'
import { FormGrid } from 'src/components/FormGrid'
import { PageStack } from 'console-web/components/PageStack'
import { SectionCard } from 'console-web/components/SectionCard'
import { tokens, radius } from 'src/theme/tokens'

// 設計稿不提供付款時限與匯率來源；後端為整份取代，這兩項以讀回的值原樣送出
const HIDDEN_FIELDS = ['paymentTimeLimitMinutes']
const FIELDS = Object.keys(SETTINGS_RULES).filter((field) => !HIDDEN_FIELDS.includes(field))

const toFormValues = (settings) => ({
  ...Object.fromEntries(Object.keys(SETTINGS_RULES).map((field) => [field, String(settings[field])])),
  rateSource: settings.rateSource,
})

const RateSyncInfo = ({ settings }) => {
  const { t } = useTranslation()
  const inUse = settings.exchangeRates?.find((rate) => rate.source === settings.rateSource)
  const items = [
    t('settings.rate.source', { source: t(`settings.rateSource.${settings.rateSource}`, { defaultValue: settings.rateSource }) }),
    t('settings.rate.lastSync', { time: formatDateTime(inUse?.lastSyncAt) }),
    t(settings.rateAvailable ? 'settings.rate.statusNormal' : 'settings.rate.statusPaused'),
  ]
  return (
    <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: '8px 24px', p: '12px 14px', bgcolor: tokens.bgPage, borderRadius: `${radius.md}px`, fontSize: 13, color: tokens.textSecondary }}>
      {items.map((text) => <span key={text}>{text}</span>)}
    </Box>
  )
}

const SettingsForm = ({ settings, onSaved }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [values, setValues] = useState(() => toFormValues(settings))
  const [submitting, setSubmitting] = useState(false)
  const [requestError, setRequestError] = useState(null)
  // 只檢查畫面上的欄位；隱藏欄位不可編輯，若讀回值不合法由後端回應錯誤
  const errors = Object.fromEntries(Object.entries(validateSettings(values)).filter(([field]) => FIELDS.includes(field)))
  const hasErrors = Object.keys(errors).length > 0

  const save = async (event) => {
    event.preventDefault()
    if (hasErrors) return
    setSubmitting(true)
    setRequestError(null)
    try {
      const saved = await settingsApi.save(toSettingsPayload(values))
      dispatch(pushNotification({ type: 'success', message: t('settings.saved') }))
      onSaved(saved)
    } catch (error) {
      if (!isHandledGlobally(error)) setRequestError(apiErrorMessage(error, t('common.loadFailed')))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Box component="form" noValidate onSubmit={save} sx={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
      <FormGrid rowGap={24}>
        {FIELDS.map((field) => {
          const error = errors[field]
          return (
            <TextField
              key={field}
              label={t(`settings.field.${field}`)}
              value={values[field]}
              error={Boolean(error)}
              helperText={error ? t(`settings.error.${error.rule}`, error) : t(`settings.fieldHint.${field}`, '')}
              onChange={(e) => setValues({ ...values, [field]: e.target.value })}
              slotProps={{ inputLabel: { shrink: true }, htmlInput: { inputMode: 'decimal' } }}
            />
          )
        })}
      </FormGrid>
      <RateSyncInfo settings={settings} />
      {requestError && <Alert severity="error">{requestError}</Alert>}
      <Typography sx={{ fontSize: 13, color: tokens.textMuted }}>{t('settings.appliesToNewOrders')}</Typography>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px', pt: '16px', borderTop: `1px solid ${tokens.bgSubtle}` }}>
        <Typography variant="body2" color="text.secondary">
          {settings.updatedBy ? t('settings.lastUpdated', { time: formatDateTime(settings.updatedAt) }) : ''}
        </Typography>
        <Button variant="contained" type="submit" disabled={hasErrors || submitting}>{t('settings.save')}</Button>
      </Box>
    </Box>
  )
}

const SettingsScreen = () => {
  const { t } = useTranslation()
  const { data, error, reload } = useRequest(settingsApi.get)
  const [saved, setSaved] = useState(null)
  const settings = saved ?? data

  let content = <Skeleton variant="rounded" height={240} />
  if (error) {
    content = (
      <Alert severity="error" action={<Button color="inherit" size="small" onClick={reload}>{t('settings.retry')}</Button>}>
        {t('common.loadFailed')}
      </Alert>
    )
  } else if (settings) {
    // key 讓儲存後的表單以伺服器回傳值重新初始化
    content = <SettingsForm key={settings.updatedAt} settings={settings} onSaved={setSaved} />
  }

  return (
    <PageStack>
      <SectionCard>{content}</SectionCard>
    </PageStack>
  )
}

export default SettingsScreen
