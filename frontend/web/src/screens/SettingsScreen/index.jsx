import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Alert, Box, Button, Skeleton, TextField } from '@mui/material'
import { settingsApi } from 'src/apis/mock/settings'
import { useRequest } from 'src/hooks/useRequest'
import { pushNotification } from 'src/slices/notificationSlice'
import { FormGrid } from 'src/components/FormGrid'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { SectionCard } from 'src/components/SectionCard'

const PAYMENT_MINUTES_RANGE = { min: 5, max: 60 }

const isValidPaymentMinutes = (value) => {
  const minutes = Number(value)
  return Number.isInteger(minutes) && minutes >= PAYMENT_MINUTES_RANGE.min && minutes <= PAYMENT_MINUTES_RANGE.max
}

const SettingsForm = ({ initialValues }) => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const [values, setValues] = useState(initialValues)
  const paymentInvalid = !isValidPaymentMinutes(values.paymentMinutes)

  const save = async (event) => {
    event.preventDefault()
    if (paymentInvalid) return
    await settingsApi.save(values)
    dispatch(pushNotification({ type: 'success', message: t('settings.saved') }))
  }

  return (
    <Box component="form" noValidate onSubmit={save} sx={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
      <FormGrid>
        {Object.keys(initialValues).map((field) => {
          const invalid = field === 'paymentMinutes' && paymentInvalid
          return (
            <TextField
              key={field}
              label={t(`settings.field.${field}`)}
              placeholder={t('settings.undecided')}
              value={values[field]}
              error={invalid}
              helperText={invalid ? t('settings.paymentMinutesInvalid', PAYMENT_MINUTES_RANGE) : undefined}
              onChange={(e) => setValues({ ...values, [field]: e.target.value })}
              slotProps={{ inputLabel: { shrink: true } }}
            />
          )
        })}
      </FormGrid>
      <Alert severity="info" icon={false}>{t('settings.rateSync')}</Alert>
      <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
        <Button variant="contained" type="submit" disabled={paymentInvalid}>{t('settings.save')}</Button>
      </Box>
    </Box>
  )
}

const SettingsScreen = () => {
  const { data } = useRequest(settingsApi.get)

  return (
    <PageStack>
      <MockNotice />
      <SectionCard>
        {data ? <SettingsForm initialValues={data} /> : <Skeleton variant="rounded" height={240} />}
      </SectionCard>
    </PageStack>
  )
}

export default SettingsScreen
