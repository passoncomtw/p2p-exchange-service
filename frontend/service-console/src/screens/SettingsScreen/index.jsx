import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Alert, Box, Button, Skeleton, TextField, Typography } from '@mui/material'
import { settingsApi } from 'src/apis/settings'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'src/hooks/useRequest'
import { pushNotification } from 'src/slices/notificationSlice'
import { SETTINGS_RULES, toSettingsPayload, validateSettings } from 'src/utils/validators'
import { formatDateTime } from 'src/utils/format'
import { FormGrid } from 'src/components/FormGrid'
import { PageStack } from 'src/components/PageStack'
import { SectionCard } from 'src/components/SectionCard'

const FIELDS = Object.keys(SETTINGS_RULES)

const toFormValues = (settings) => Object.fromEntries(FIELDS.map((field) => [field, String(settings[field])]))

const SettingsForm = ({ settings, onSaved }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [values, setValues] = useState(() => toFormValues(settings))
  const [submitting, setSubmitting] = useState(false)
  const [requestError, setRequestError] = useState(null)
  const errors = validateSettings(values)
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
      <FormGrid>
        {FIELDS.map((field) => {
          const error = errors[field]
          return (
            <TextField
              key={field}
              label={t(`settings.field.${field}`)}
              value={values[field]}
              error={Boolean(error)}
              helperText={error ? t(`settings.error.${error.rule}`, error) : undefined}
              onChange={(e) => setValues({ ...values, [field]: e.target.value })}
              slotProps={{ inputLabel: { shrink: true }, htmlInput: { inputMode: 'decimal' } }}
            />
          )
        })}
      </FormGrid>
      {requestError && <Alert severity="error">{requestError}</Alert>}
      <Alert severity="info" icon={false}>{t('settings.appliesToNewOrders')}</Alert>
      <Alert severity="info" icon={false}>{t('settings.rateSync')}</Alert>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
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
