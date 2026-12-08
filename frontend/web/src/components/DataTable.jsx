import { useTranslation } from 'react-i18next'
import { Alert, Paper, Skeleton, Table, TableBody, TableCell, TableContainer, TableHead, TableRow } from '@mui/material'
import { tokens, fontFamily } from 'src/theme/tokens'

const SKELETON_ROWS = 5

const cellSx = (column) => ({
  py: '12px',
  fontFamily: column.mono ? fontFamily.mono : undefined,
  textAlign: column.align,
})

const MessageRow = ({ colSpan, children }) => (
  <TableRow>
    <TableCell colSpan={colSpan} align="center" sx={{ py: '40px', color: tokens.textMuted }}>
      {children}
    </TableCell>
  </TableRow>
)

// columns: [{ key, label, align, mono, render(row) }]
export const DataTable = ({ columns, rows, rowKey = 'id', loading, error, emptyText, minWidth }) => {
  const { t } = useTranslation()

  const renderBody = () => {
    if (loading) {
      return Array.from({ length: SKELETON_ROWS }, (_, index) => (
        <TableRow key={index}>
          {columns.map((column) => (
            <TableCell key={column.key}><Skeleton variant="text" /></TableCell>
          ))}
        </TableRow>
      ))
    }
    if (error) {
      return (
        <MessageRow colSpan={columns.length}>
          <Alert severity="error">{t('common.loadFailed')}</Alert>
        </MessageRow>
      )
    }
    if (!rows?.length) {
      return <MessageRow colSpan={columns.length}>{emptyText ?? t('common.empty')}</MessageRow>
    }
    return rows.map((row) => (
      <TableRow key={row[rowKey]} hover>
        {columns.map((column) => (
          <TableCell key={column.key} sx={cellSx(column)}>
            {column.render ? column.render(row) : row[column.key]}
          </TableCell>
        ))}
      </TableRow>
    ))
  }

  return (
    <TableContainer component={Paper} variant="outlined">
      <Table size="small" sx={{ minWidth }}>
        <TableHead>
          <TableRow>
            {columns.map((column) => (
              <TableCell key={column.key} align={column.align} sx={{ py: '12px', fontSize: 12, color: tokens.textMuted }}>
                {column.label}
              </TableCell>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>{renderBody()}</TableBody>
      </Table>
    </TableContainer>
  )
}
