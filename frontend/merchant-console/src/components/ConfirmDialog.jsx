import { useTranslation } from 'react-i18next'
import { Typography } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { PrimaryButton, SecondaryButton } from './Buttons'
import { Modal, ModalActions } from './Modal'
import { SummaryList } from './SummaryList'

export const ConfirmDialog = ({ title, items, warning, confirmLabel, busy, danger, onConfirm, onClose }) => {
  const { t } = useTranslation()

  return (
    <Modal title={title} onClose={busy ? undefined : onClose}>
      <SummaryList items={items} />
      <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>{warning}</Typography>
      <ModalActions>
        <SecondaryButton disabled={busy} onClick={onClose}>{t('common.back')}</SecondaryButton>
        <PrimaryButton color={danger ? 'error' : 'primary'} disabled={busy} onClick={onConfirm}>{confirmLabel}</PrimaryButton>
      </ModalActions>
    </Modal>
  )
}
