import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { PrimaryButton, SecondaryButton } from './Buttons'
import { Modal, ModalActions } from './Modal'
import { SummaryList } from './SummaryList'

// children 為確認前需另外輸入的欄位（例如二次驗證碼）；confirmDisabled 為 true 時不可送出
export const ConfirmDialog = ({ title, items, warning, confirmLabel, busy, danger, confirmDisabled = false, onConfirm, onClose, children }) => {
  const { t } = useTranslation()

  return (
    <Modal title={title} onClose={busy ? undefined : onClose}>
      <SummaryList items={items} />
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>{warning}</Typography>
      {children}
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.back')}</SecondaryButton>
        <PrimaryButton color={danger ? 'error' : 'primary'} disabled={busy || confirmDisabled} onClick={onConfirm}>{confirmLabel}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
