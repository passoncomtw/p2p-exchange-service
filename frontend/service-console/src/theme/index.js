import { createTheme } from '@mui/material/styles'
import { tokens, radius, fontFamily } from './tokens'

const theme = createTheme({
  palette: {
    primary: { main: tokens.primary, dark: tokens.primaryHover, contrastText: '#FFFFFF' },
    success: { main: tokens.success, light: tokens.successBg },
    warning: { main: tokens.warning, light: tokens.warningBg },
    error: { main: tokens.danger, light: tokens.dangerBg },
    text: {
      primary: tokens.textPrimary,
      secondary: tokens.textSecondary,
      disabled: tokens.textDisabled,
    },
    background: { default: tokens.bgPage, paper: tokens.bgCard },
    divider: tokens.borderDefault,
  },
  shape: { borderRadius: radius.md },
  typography: {
    fontFamily: fontFamily.sans,
    button: { textTransform: 'none', fontWeight: 600 },
  },
  components: {
    MuiCssBaseline: {
      styleOverrides: {
        body: { backgroundColor: tokens.bgPage, color: tokens.textPrimary },
      },
    },
    MuiButton: {
      defaultProps: { disableElevation: true },
      styleOverrides: {
        root: {
          borderRadius: radius.md,
          // 次要按鈕（外框、中性色）依設計稿使用淺灰框線
          variants: [{ props: { variant: 'outlined', color: 'inherit' }, style: { borderColor: tokens.borderStrong } }],
        },
      },
    },
    MuiPaper: {
      styleOverrides: { rounded: { borderRadius: radius.lg } },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        root: { borderRadius: radius.md },
        notchedOutline: { borderColor: tokens.borderStrong },
      },
    },
    MuiTableCell: {
      styleOverrides: { root: { whiteSpace: 'nowrap' } },
    },
    MuiChip: {
      styleOverrides: { root: { borderRadius: radius.sm, fontWeight: 600 } },
    },
  },
})

export default theme
