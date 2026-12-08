import { useState } from 'react'
import { Alert, Box, Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { Field, Modal, ModalActions, PrimaryButton, SecondaryButton } from 'src/merchant/components/ui'
import { listingTermsError } from 'src/merchant/utils/listingForm'
import { toUnits, truncateUnits } from 'src/merchant/utils/money'

const asInput = (value) => truncateUnits(toUnits(value), 18)

// 後端沒有修改掛單的 API，儲存停用，避免讓商家誤以為單價已變更
export const EditListingDialog = ({ listing, onClose }) => {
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
    <Modal title={`編輯掛單 #${listing.id}`} onClose={onClose}>
      <Field id="ed-price" label="單價（TWD / USDT）" {...bind('price')} />
      <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, minmax(0, 1fr))', gap: '12px' }}>
        <Field id="ed-min" label="單筆最低（TWD）" {...bind('min')} />
        <Field id="ed-max" label="單筆最高（TWD）" {...bind('max')} />
      </Box>
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>
        修改只套用到新訂單；進行中的訂單維持下單時的單價。總量無法修改，需要增加請另建掛單。
      </Typography>
      {error && <Typography role="alert" sx={{ fontSize: 13, color: tokens.danger }}>{error}</Typography>}
      <Alert severity="info">修改掛單功能尚未開放，目前無法儲存。</Alert>
      <ModalActions>
        <SecondaryButton onClick={onClose}>取消</SecondaryButton>
        <PrimaryButton disabled>儲存</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
