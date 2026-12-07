import { Box, Button, Dialog, MenuItem, OutlinedInput, Paper, Select, Typography } from '@mui/material'
import { tokens, radius } from 'src/theme/tokens'
import { FilterTabs } from 'src/components/FilterTabs'
import { merchantColors, monoSx } from 'src/merchant/theme'

export const Tabs = (props) => <FilterTabs {...props} selectedColor={tokens.textPrimary} />

export const buttonSx = { minHeight: 44, px: '18px', fontSize: 15, fontWeight: 500, whiteSpace: 'nowrap' }

export const PrimaryButton = ({ sx, ...props }) => (
  <Button variant="contained" sx={{ ...buttonSx, ...sx }} {...props} />
)

export const SecondaryButton = ({ sx, ...props }) => (
  <Button variant="outlined" color="inherit" sx={{ ...buttonSx, fontWeight: 400, borderColor: tokens.borderStrong, bgcolor: tokens.bgCard, ...sx }} {...props} />
)

export const Row = ({ children, sx }) => (
  <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'space-between', alignItems: 'center', gap: '12px', ...sx }}>
    {children}
  </Box>
)

export const Field = ({ id, label, hint, ...props }) => (
  <Box sx={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 0 }}>
    <Typography component="label" htmlFor={id} sx={{ fontSize: 14, fontWeight: 500 }}>{label}</Typography>
    <OutlinedInput id={id} autoComplete="off" sx={{ height: 46, bgcolor: tokens.bgCard, ...monoSx }} {...props} />
    {hint && <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{hint}</Typography>}
  </Box>
)

const CLOSED_CURRENCIES = ['ETH', 'TWD', 'HKD']

export const CurrencyPicker = () => (
  <Select size="small" value="USDT" inputProps={{ 'aria-label': '幣別' }} sx={{ height: 40, fontSize: 14, bgcolor: tokens.bgCard }}>
    <MenuItem value="USDT">USDT</MenuItem>
    {CLOSED_CURRENCIES.map((currency) => (
      <MenuItem key={currency} value={currency} disabled>{currency}（未開放）</MenuItem>
    ))}
  </Select>
)

export const Modal = ({ title, onClose, children, maxWidth = 440 }) => (
  <Dialog
    open
    onClose={onClose}
    aria-label={typeof title === 'string' ? title : undefined}
    slotProps={{ paper: { sx: { width: '100%', maxWidth, m: '16px', p: '24px', gap: '14px', borderRadius: '16px' } } }}
  >
    <Typography component="h2" sx={{ fontSize: 20, fontWeight: 700 }}>{title}</Typography>
    {children}
  </Dialog>
)

export const ModalActions = ({ children }) => (
  <Box sx={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: '10px' }}>{children}</Box>
)

export const SummaryList = ({ items }) => (
  <Box component="dl" sx={{ m: 0, p: '14px 16px', bgcolor: tokens.bgPage, borderRadius: '12px', display: 'flex', flexDirection: 'column', gap: '10px', fontSize: 14 }}>
    {items.map(([label, value]) => (
      <Box key={label} sx={{ display: 'flex', justifyContent: 'space-between', gap: '12px' }}>
        <Box component="dt" sx={{ color: tokens.textMuted }}>{label}</Box>
        <Box component="dd" sx={{ m: 0, textAlign: 'right', wordBreak: 'break-all', ...monoSx }}>{value}</Box>
      </Box>
    ))}
  </Box>
)

export const ConfirmDialog = ({ title, items, warning, confirmLabel, busy, danger, onConfirm, onClose }) => (
  <Modal title={title} onClose={busy ? undefined : onClose}>
    <SummaryList items={items} />
    <Typography sx={{ fontSize: 13, lineHeight: 1.6, color: tokens.warning }}>{warning}</Typography>
    <ModalActions>
      <SecondaryButton disabled={busy} onClick={onClose}>返回</SecondaryButton>
      <PrimaryButton color={danger ? 'error' : 'primary'} disabled={busy} onClick={onConfirm}>{confirmLabel}</PrimaryButton>
    </ModalActions>
  </Modal>
)

export const StatCard = ({ label, value, note, dark }) => (
  <Paper
    variant="outlined"
    sx={{ p: '20px', display: 'flex', flexDirection: 'column', gap: '6px', borderRadius: `${radius.lg}px`, ...(dark && { bgcolor: tokens.textPrimary, color: tokens.bgCard, borderColor: tokens.textPrimary }) }}
  >
    <Typography sx={{ fontSize: 13, color: dark ? merchantColors.sidebarTagline : tokens.textMuted }}>{label}</Typography>
    <Typography sx={{ fontSize: 28, fontWeight: 600, wordBreak: 'break-all', ...monoSx }}>{value}</Typography>
    {note && <Typography sx={{ fontSize: 12, color: tokens.textMuted }}>{note}</Typography>}
  </Paper>
)
