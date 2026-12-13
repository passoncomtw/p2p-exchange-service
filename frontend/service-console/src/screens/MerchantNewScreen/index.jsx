import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useDispatch } from 'react-redux'
import { Link, useNavigate } from 'react-router'
import { Box, Button, Typography } from '@mui/material'
import { merchantsApi } from 'src/apis/merchants'
import { apiErrorMessage, isHandledGlobally } from 'src/apis/errors'
import { pushNotification } from 'console-web/slices/notificationSlice'
import { Field } from 'src/components/Field'
import { FormGrid } from 'src/components/FormGrid'
import { PageStack } from 'console-web/components/PageStack'
import { SectionCard } from 'console-web/components/SectionCard'
import { TemporaryPasswordDialog } from 'src/components/TemporaryPasswordDialog'
import { isContactPhone, isEmail, isTaxId, MERCHANT_FIELD_MAX_LENGTH } from 'src/utils/validators'
import { tokens, radius } from 'src/theme/tokens'

const FIELDS = ['name', 'legalEntity', 'taxId', 'contactName', 'contactPhone', 'loginEmail']
const EMPTY_FORM = Object.fromEntries(FIELDS.map((field) => [field, '']))

const tooLong = (field, value) => [...value].length > MERCHANT_FIELD_MAX_LENGTH[field]

// 統一編號選填與手機格式依設計稿，其餘與後端 service/merchant_admin 一致（後端仍會再驗證）；回傳 [i18n key, 參數]
const findFormError = (values) => {
  if (!values.name) return ['nameRequired']
  if (tooLong('name', values.name)) return ['nameTooLong', { max: MERCHANT_FIELD_MAX_LENGTH.name }]
  if (!values.legalEntity) return ['legalEntityRequired']
  if (tooLong('legalEntity', values.legalEntity)) return ['legalEntityTooLong', { max: MERCHANT_FIELD_MAX_LENGTH.legalEntity }]
  if (values.taxId && !isTaxId(values.taxId)) return ['taxIdInvalid']
  if (!values.contactName) return ['contactNameRequired']
  if (tooLong('contactName', values.contactName)) return ['contactNameTooLong', { max: MERCHANT_FIELD_MAX_LENGTH.contactName }]
  if (!isContactPhone(values.contactPhone)) return ['contactPhoneInvalid']
  if (!isEmail(values.loginEmail)) return ['loginEmailInvalid']
  return null
}

const MerchantNewScreen = () => {
  const { t } = useTranslation()
  const dispatch = useDispatch()
  const navigate = useNavigate()
  const [form, setForm] = useState(EMPTY_FORM)
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)
  const [issued, setIssued] = useState(null)

  const change = (field) => (event) => {
    setForm({ ...form, [field]: event.target.value })
    setError(null)
  }

  const submit = async (event) => {
    event.preventDefault()
    if (submitting) return
    const values = Object.fromEntries(FIELDS.map((field) => [field, form[field].trim()]))
    const formError = findFormError(values)
    if (formError) {
      setError(t(`merchant.error.${formError[0]}`, formError[1]))
      return
    }
    setSubmitting(true)
    try {
      // 後端沒有寄信功能，臨時密碼只在對話框顯示一次，關閉後回到列表
      const created = await merchantsApi.create(values)
      dispatch(pushNotification({ type: 'success', message: t('merchant.created', { name: values.name }) }))
      setIssued(created)
    } catch (requestError) {
      if (!isHandledGlobally(requestError)) setError(apiErrorMessage(requestError, t('common.loadFailed')))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <PageStack>
      <SectionCard sx={{ p: '24px' }}>
        <Box component="form" noValidate onSubmit={submit} sx={{ display: 'flex', flexDirection: 'column', gap: '18px' }}>
          <FormGrid minWidth={280}>
            {FIELDS.map((field) => (
              <Field
                key={field}
                label={t(`merchant.form.${field}`)}
                placeholder={t(`merchant.placeholder.${field}`)}
                value={form[field]}
                onChange={change(field)}
              />
            ))}
          </FormGrid>
          <Typography sx={{ p: '14px 16px', bgcolor: tokens.bgPage, borderRadius: `${radius.md}px`, fontSize: 13, lineHeight: 1.7, color: tokens.textSecondary }}>
            {t('merchant.createHint')}
          </Typography>
          {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{error}</Typography>}
          <Box sx={{ display: 'flex', justifyContent: 'flex-end', gap: '10px' }}>
            <Button variant="outlined" color="inherit" component={Link} to="/merchants">{t('common.cancel')}</Button>
            <Button variant="contained" type="submit" disabled={submitting}>{t('merchant.submit')}</Button>
          </Box>
        </Box>
      </SectionCard>
      {issued && (
        <TemporaryPasswordDialog username={issued.loginEmail} temporaryPassword={issued.temporaryPassword} onClose={() => navigate('/merchants')} />
      )}
    </PageStack>
  )
}

export default MerchantNewScreen
