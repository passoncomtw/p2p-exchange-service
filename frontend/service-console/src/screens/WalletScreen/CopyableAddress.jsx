import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Box, IconButton } from '@mui/material'
import { Check, ContentCopy } from '@mui/icons-material'
import { fontFamily } from 'src/theme/tokens'

const HEAD_LENGTH = 6
const TAIL_LENGTH = 4

const shorten = (address) =>
  address.length > HEAD_LENGTH + TAIL_LENGTH ? `${address.slice(0, HEAD_LENGTH)}…${address.slice(-TAIL_LENGTH)}` : address

// 下發地址：列表以 full=false 縮短顯示（滑過可看完整地址），兩種顯示都可複製完整地址
export const CopyableAddress = ({ address, full = false }) => {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)

  const copy = async () => {
    await navigator.clipboard.writeText(address)
    setCopied(true)
  }

  return (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: '4px' }}>
      <Box component="span" title={address} sx={{ fontFamily: fontFamily.mono, wordBreak: full ? 'break-all' : undefined }}>
        {full ? address : shorten(address)}
      </Box>
      <IconButton size="small" aria-label={t(copied ? 'wallet.addressCopied' : 'wallet.copyAddress')} onClick={copy}>
        {copied ? <Check fontSize="inherit" /> : <ContentCopy fontSize="inherit" />}
      </IconButton>
    </Box>
  )
}
