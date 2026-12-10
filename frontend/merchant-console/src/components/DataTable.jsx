import { useTranslation } from 'react-i18next'
import { Alert, Box } from '@mui/material'
import { tokens } from 'src/theme/tokens'
import { monoSx } from 'src/theme/sx'

export const cardSx = { bgcolor: tokens.bgCard, border: `1px solid ${tokens.borderDefault}`, borderRadius: '14px' }

const headSx = (column) => ({ p: '12px 16px', fontWeight: 500, textAlign: column.align ?? 'left', width: column.width, boxSizing: 'content-box' })

const cellSx = (column, cellPadding) => ({
  p: column.compact ? '10px 16px' : cellPadding,
  textAlign: column.align ?? 'left',
  ...(column.mono && monoSx),
  ...column.sx,
})

const Message = ({ colSpan, children }) => (
  <tr>
    <Box component="td" colSpan={colSpan} sx={{ p: '40px 16px', textAlign: 'center', color: tokens.textMuted }}>{children}</Box>
  </tr>
)

// columns: [{ key, label, align, width, mono, compact, sx, render(row) }]
export const DataTable = ({ columns, rows, rowKey = 'id', loading, error, emptyText, minWidth, cellPadding = '14px 16px', emptyOutside = false }) => {
  const { t } = useTranslation()

  const renderBody = () => {
    if (loading) return <Message colSpan={columns.length}>{t('common.loading')}</Message>
    if (error) return <Message colSpan={columns.length}><Alert severity="error">{t('common.loadFailed')}</Alert></Message>
    if (!rows?.length) return emptyOutside ? null : <Message colSpan={columns.length}>{emptyText ?? t('common.empty')}</Message>
    return rows.map((row) => (
      <Box component="tr" key={row[rowKey]} sx={{ borderBottom: `1px solid ${tokens.bgSubtle}` }}>
        {columns.map((column) => (
          <Box component="td" key={column.key} sx={cellSx(column, cellPadding)}>
            {column.render ? column.render(row) : row[column.key]}
          </Box>
        ))}
      </Box>
    ))
  }

  const empty = emptyOutside && !loading && !error && !rows?.length

  return (
    <>
    <Box sx={{ ...cardSx, overflowX: 'auto' }}>
      <Box component="table" sx={{ width: '100%', minWidth, borderCollapse: 'collapse', fontSize: 14 }}>
        <thead>
          <Box component="tr" sx={{ fontSize: 12, color: tokens.textMuted, borderBottom: `1px solid ${tokens.borderDefault}` }}>
            {columns.map((column) => <Box component="th" key={column.key} sx={headSx(column)}>{column.label}</Box>)}
          </Box>
        </thead>
        <tbody>{renderBody()}</tbody>
      </Box>
    </Box>
    {empty && <Box component="p" sx={{ ...cardSx, m: 0, p: '32px', textAlign: 'center', fontSize: 14, color: tokens.textMuted }}>{emptyText}</Box>}
    </>
  )
}
