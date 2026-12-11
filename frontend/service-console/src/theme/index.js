import { createTheme } from '@mui/material/styles'
import { tokens, radius, fontFamily } from './tokens'

// 設計稿未指定行高與字距，取消 MUI 預設值
const plainText = { lineHeight: 'normal', letterSpacing: 'normal' }

const backdropSx = { '& > .MuiBackdrop-root': { backgroundColor: tokens.backdrop } }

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
    body1: plainText,
    body2: plainText,
    button: { ...plainText, textTransform: 'none', fontWeight: 400 },
  },
  components: {
    MuiCssBaseline: {
      styleOverrides: {
        body: { backgroundColor: tokens.bgPage, color: tokens.textPrimary, ...plainText },
      },
    },
    MuiButton: {
      defaultProps: { disableElevation: true },
      styleOverrides: {
        root: {
          borderRadius: radius.md,
          minWidth: 0,
          minHeight: 44,
          padding: '0 18px',
          fontSize: 15,
          variants: [
            // 次要按鈕（外框、中性色）依設計稿使用淺灰框線、白底
            { props: { variant: 'outlined', color: 'inherit' }, style: { borderColor: tokens.borderStrong, backgroundColor: tokens.bgCard } },
            { props: { variant: 'outlined', color: 'error' }, style: { borderColor: tokens.dangerBorder, backgroundColor: tokens.bgCard } },
            { props: { variant: 'contained' }, style: { padding: '0 22px', fontWeight: 500 } },
            // 表格內按鈕
            { props: { size: 'small' }, style: { minHeight: 38, borderRadius: radius.sm, padding: '0 12px', fontSize: 13, fontWeight: 400 } },
          ],
        },
      },
    },
    MuiPaper: {
      styleOverrides: { rounded: { borderRadius: radius.lg } },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        root: { borderRadius: radius.md, backgroundColor: tokens.bgCard },
        notchedOutline: { borderColor: tokens.borderStrong },
      },
    },
    MuiTableContainer: {
      styleOverrides: {
        root: {
          '& .MuiTableCell-head': {
            padding: '12px 16px', fontSize: 12, fontWeight: 500, lineHeight: 'normal', color: tokens.textMuted, borderBottomColor: tokens.borderDefault,
          },
          '& .MuiTableCell-body': { padding: '14px 16px', fontSize: 14, borderBottomColor: tokens.bgSubtle },
          // 含按鈕的列，儲存格上下留白等同 10px
          '& .MuiTableCell-body .MuiButton-sizeSmall': { marginTop: -4, marginBottom: -4 },
          '& .MuiTableRow-hover:hover': { backgroundColor: 'transparent' },
        },
      },
    },
    MuiTableCell: {
      styleOverrides: { root: { whiteSpace: 'nowrap' } },
    },
    MuiChip: {
      styleOverrides: {
        root: { height: 24, borderRadius: 6, fontSize: 12, fontWeight: 500 },
        label: { paddingLeft: 9, paddingRight: 9 },
      },
    },
    MuiDrawer: { styleOverrides: { root: backdropSx } },
    MuiDialog: {
      styleOverrides: { root: backdropSx, paper: { borderRadius: 16, maxWidth: 460 } },
    },
    MuiDialogTitle: { styleOverrides: { root: { padding: '24px 24px 14px', fontSize: 20, fontWeight: 700, lineHeight: 'normal' } } },
    MuiDialogContent: { styleOverrides: { root: { padding: '0 24px 14px' } } },
    MuiDialogActions: { styleOverrides: { root: { padding: '0 24px 24px', gap: 10, '& > :not(style) ~ :not(style)': { marginLeft: 0 } } } },
  },
})

export default theme
