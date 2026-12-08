import { useState } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { tokens } from 'src/theme/tokens'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { Field } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { listingTermsError } from 'src/utils/listingForm'
import { toUnits, truncateUnits } from 'src/utils/money'

const asInput = (value) => truncateUnits(toUnits(value), 18)

// 後端沒有修改掛單的 API，儲存停用，避免讓商家誤以為單價已變更
export const EditListingDialog = ({ listing, onClose }) => {
  const { t } = useTranslation()
  const [form, setForm] = useState({
    price: asInput(listing.price),
    min: asInput(listing.minOrderFiat),
    max: asInput(listing.maxOrderFiat),
  })
  const error = listingTermsError(form)

  const bind = (name) => ({
    value: form[name],
    inputProps: { inputMode: 'decimal' },
    onChange: (event) => setForm({ ...form, [name]: event.target.value.trim() }),
  })

  return (
    <Modal title={t('listing.edit.title', { id: listing.id })} onClose={onClose}>
      <Field id="ed-price" label={t('listing.field.price')} {...bind('price')} />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px' }}>
        <Field id="ed-min" label={t('listing.field.min')} {...bind('min')} />
        <Field id="ed-max" label={t('listing.field.max')} {...bind('max')} />
      </Box>
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>
        {t('listing.edit.note')}
      </Typography>
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{t(error)}</Typography>}
      <Alert severity="info">{t('listing.edit.unavailable')}</Alert>
      <ModalActions>
        <SecondaryButton onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled>{t('common.save')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
