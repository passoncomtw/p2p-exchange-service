import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Link, useNavigate } from 'react-router'
import { Alert, Box, Button, TextField } from '@mui/material'
import { merchantsApi } from 'src/apis/mock/merchants'
import { pushNotification } from 'src/slices/notificationSlice'
import { FormGrid } from 'src/components/FormGrid'
import { MockNotice } from 'src/components/MockNotice'
import { PageStack } from 'src/components/PageStack'
import { SectionCard } from 'src/components/SectionCard'
import { isEmail, isMobilePhone, isTaxId } from 'src/utils/validators'

const FIELDS = ['name', 'entity', 'taxId', 'contact', 'phone', 'email']
const EMPTY_FORM = Object.fromEntries(FIELDS.map((field) => [field, '']))

const findFormError = ({ name, entity, taxId, contact, phone, email }) => {
  if (!name) return 'nameRequired'
  if (!entity) return 'entityRequired'
  if (taxId && !isTaxId(taxId)) return 'taxIdInvalid'
  if (!contact) return 'contactRequired'
  if (!isMobilePhone(phone)) return 'phoneInvalid'
  if (!isEmail(email)) return 'emailInvalid'
  return null
}

const MerchantNewScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const navigate = useNavigate()
  const [form, setForm] = useState(EMPTY_FORM)
  const [errorKey, setErrorKey] = useState(null)

  const change = (field) => (event) => {
    setForm({ ...form, [field]: event.target.value })
    setErrorKey(null)
  }

  const submit = async (event) => {
    event.preventDefault()
    const values = Object.fromEntries(FIELDS.map((field) => [field, form[field].trim()]))
    const error = findFormError(values) ?? (await merchantsApi.isNameTaken(values.name) ? 'nameTaken' : null)
    if (error) {
      setErrorKey(error)
      return
    }
    await merchantsApi.create(values)
    dispatch(pushNotification({ type: 'success', message: t('merchant.created') }))
    navigate('/merchants')
  }

  return (
    <PageStack>
      <MockNotice />
      <SectionCard>
        <Box component="form" noValidate onSubmit={submit} sx={{ display: 'flex', flexDirection: 'column', gap: '18px' }}>
          <FormGrid minWidth={280}>
            {FIELDS.map((field) => (
              <TextField
                key={field}
                label={t(`merchant.form.${field}`)}
                placeholder={t(`merchant.placeholder.${field}`)}
                value={form[field]}
                onChange={change(field)}
              />
            ))}
          </FormGrid>
          <Alert severity="info" icon={false}>{t('merchant.createHint')}</Alert>
          {errorKey && <Alert severity="error">{t(`merchant.error.${errorKey}`)}</Alert>}
          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '10px' }}>
            <Button variant="outlined" color="inherit" component={Link} to="/merchants">{t('common.cancel')}</Button>
            <Button variant="contained" type="submit">{t('merchant.submit')}</Button>
          </Box>
        </Box>
      </SectionCard>
    </PageStack>
  )
}

export default MerchantNewScreen
