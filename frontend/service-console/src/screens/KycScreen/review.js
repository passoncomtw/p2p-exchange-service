const REASON_MAX_LENGTH = 100
const PHOTO_MIME_TYPES = ['image/jpeg', 'image/png']
const BASE64_RE = /^[A-Za-z0-9+/]+={0,2}$/

// 只接受後端宣告的兩種圖片格式與標準 base64，其餘一律不顯示
export const photoDataUrl = (photo) => {
  if (!photo || !PHOTO_MIME_TYPES.includes(photo.mime) || typeof photo.base64 !== 'string' || !BASE64_RE.test(photo.base64)) {
    return null
  }
  return `data:${photo.mime};base64,${photo.base64}`
}

// 與後端相同：去除前後空白後 1 至 100 字
export const isValidRejectReason = (reason) => {
  const length = Array.from(reason.trim()).length
  return length > 0 && length <= REASON_MAX_LENGTH
}
