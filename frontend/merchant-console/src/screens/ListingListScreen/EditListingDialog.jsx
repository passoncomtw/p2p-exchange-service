import { useState } from 'react'
import { Box } from '@mui/material'
import { useTranslation } from 'react-i18next'
import { listingsApi } from 'src/apis/listings'
import { SUBMIT_RESULT, useSubmit } from 'src/hooks/useSubmit'
import { tokens } from 'src/theme/tokens'
import { PrimaryButton, SecondaryButton } from 'src/components/Buttons'
import { Field, labelSx, TextInput } from 'src/components/Field'
import { Modal, ModalActions } from 'src/components/Modal'
import { listingTermsError } from 'src/utils/listingForm'
import { toUnits, truncateUnits } from 'src/utils/money'
import { monoSx } from 'src/theme/sx'
import { formatListingId } from 'src/utils/records'

const asInput = (value) => truncateUnits(toUnits(value), 18)

export const EditListingDialog = ({ listing, onClose, onDone }) => {
  const { t } = useTranslation()
  const [form, setForm] = useState({
    price: asInput(listing.price),
    min: asInput(listing.minOrderFiat),
    max: asInput(listing.maxOrderFiat),
  })
  const error = listingTermsError(form)
  const { busy, submit } = useSubmit()

  // 後端拒絕時保留表單供修改
  const save = async () => {
    const result = await submit(
      () => listingsApi.update(listing.id, { price: form.price, minOrderFiat: form.min, maxOrderFiat: form.max }),
      t('listing.edit.done'),
    )
    if (result === SUBMIT_RESULT.done || result === SUBMIT_RESULT.unknown) onDone()
  }

  const bind = (name) => ({
    value: form[name],
    inputMode: 'decimal',
    onChange: (event) => setForm({ ...form, [name]: event.target.value.trim() }),
  })

  const title = (
    <>
      {t('listing.edit.title')}{' '}
      <Box component="span" sx={{ ...monoSx, fontSize: 15, fontWeight: 500, color: tokens.textMuted }}>
        {formatListingId(listing.id)}・{t(`common.type.${listing.type}`)}
      </Box>
    </>
  )

  return (
    <Modal title={title} label={t('listing.edit.title')} onClose={busy ? undefined : onClose}>
      <Box component="label" htmlFor="ed-price" sx={labelSx}>{t('listing.field.price')}</Box>
      <TextInput id="ed-price" {...bind('price')} />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px' }}>
        <Field id="ed-min" label={t('listing.field.min')} {...bind('min')} />
        <Field id="ed-max" label={t('listing.field.max')} {...bind('max')} />
      </Box>
      <Box component="p" sx={{ m: 0, fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>{t('listing.edit.note')}</Box>
      {error && <Box component="p" role="alert" sx={{ m: 0, fontSize: 13, color: tokens.danger }}>{t(error)}</Box>}
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.cancel')}</SecondaryButton>
        <PrimaryButton disabled={busy || Boolean(error)} onClick={save}>{t('common.save')}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
