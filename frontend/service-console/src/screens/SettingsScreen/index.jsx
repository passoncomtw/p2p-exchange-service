import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Alert, Box, Button, MenuItem, Skeleton, TextField, Typography } from '@mui/material'
import { settingsApi } from 'src/apis/settings'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { useRequest } from 'console-web/hooks/useRequest'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { RATE_SOURCES, SETTINGS_RULES, toSettingsPayload, validateSettings } from 'src/utils/validators'
import { EMPTY, formatDateTime } from 'src/utils/format'
import { DataTable } from 'console-web/components/DataTable'
import { FormGrid } from 'src/components/FormGrid'
import { PageStack } from 'console-web/components/PageStack'
import { SectionCard } from 'console-web/components/SectionCard'
import { StatusChip } from 'src/components/StatusChip'

const FIELDS = Object.keys(SETTINGS_RULES)

const toFormValues = (settings) => ({
  ...Object.fromEntries(FIELDS.map((field) => [field, String(settings[field])])),
  rateSource: settings.rateSource,
})

// 各匯率來源最近一次同步與最近一次成功；rateAvailable 為使用中來源 180 分鐘內是否有成功同步
const RateSyncStatus = ({ settings }) => {
  const { t } = useTranslation()
  const columns = [
    {
      key: 'source',
      label: t('settings.rate.column.source'),
      render: (r) => (
        <Box sx={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
          {t(`settings.rateSource.${r.source}`)}
          {r.source === settings.rateSource && <StatusChip tone="info" label={t('settings.rate.inUse')} />}
        </Box>
      ),
    },
    { key: 'lastSyncAt', label: t('settings.rate.column.lastSyncAt'), mono: true, render: (r) => formatDateTime(r.lastSyncAt) },
    {
      key: 'lastSyncSuccess',
      label: t('settings.rate.column.result'),
      render: (r) => {
        if (r.lastSyncSuccess === null || r.lastSyncSuccess === undefined) return EMPTY
        return (
          <Box sx={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
            <StatusChip
              tone={r.lastSyncSuccess ? 'success' : 'danger'}
              label={t(r.lastSyncSuccess ? 'settings.rate.success' : 'settings.rate.failed')}
            />
            {r.lastError && <Typography variant="caption" color="text.secondary">{r.lastError}</Typography>}
          </Box>
        )
      },
    },
    {
      key: 'lastSuccessRate',
      label: t('settings.rate.column.lastSuccessRate'),
      mono: true,
      render: (r) => (r.lastSuccessRate ? t('settings.rate.rateValue', { rate: r.lastSuccessRate }) : EMPTY),
    },
    { key: 'lastSuccessAt', label: t('settings.rate.column.lastSuccessAt'), mono: true, render: (r) => formatDateTime(r.lastSuccessAt) },
  ]

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
      <Typography component="h3" sx={{ fontSize: 15, fontWeight: 600 }}>{t('settings.rate.title')}</Typography>
      <Alert severity={settings.rateAvailable ? 'success' : 'warning'}>
        {t(settings.rateAvailable ? 'settings.rate.available' : 'settings.rate.unavailable')}
      </Alert>
      <DataTable columns={columns} rows={settings.exchangeRates ?? []} rowKey="source" />
    </Box>
  )
}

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
        <TextField
          select
          label={t('settings.field.rateSource')}
          value={values.rateSource ?? ''}
          error={Boolean(errors.rateSource)}
          helperText={errors.rateSource ? t('settings.error.required') : undefined}
          onChange={(e) => setValues({ ...values, rateSource: e.target.value })}
          slotProps={{ inputLabel: { shrink: true } }}
        >
          {RATE_SOURCES.map((source) => <MenuItem key={source} value={source}>{t(`settings.rateSource.${source}`)}</MenuItem>)}
        </TextField>
      </FormGrid>
      {requestError && <Alert severity="error">{requestError}</Alert>}
      <Alert severity="info" icon={false}>{t('settings.appliesToNewOrders')}</Alert>
      <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
        <Typography variant="body2" color="text.secondary">
          {settings.updatedBy ? t('settings.lastUpdated', { time: formatDateTime(settings.updatedAt) }) : ''}
        </Typography>
        <Button variant="contained" type="submit" disabled={hasErrors || submitting}>{t('settings.save')}</Button>
      </Box>
      <RateSyncStatus settings={settings} />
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
