import { describe, expect, it } from 'vitest'
import { isValidRejectReason, photoDataUrl } from './review'

describe('photoDataUrl', () => {
  it('JPEG 與 PNG 轉為 data URL', () => {
    expect(photoDataUrl({ mime: 'image/png', base64: 'iVBORw0KGgo=' })).toBe('data:image/png;base64,iVBORw0KGgo=')
    expect(photoDataUrl({ mime: 'image/jpeg', base64: '/9j/4AAQ' })).toBe('data:image/jpeg;base64,/9j/4AAQ')
  })

  it('其他格式或非 base64 內容不顯示', () => {
    expect(photoDataUrl({ mime: 'image/svg+xml', base64: 'PHN2Zz4=' })).toBeNull()
    expect(photoDataUrl({ mime: 'text/html', base64: 'PGI+' })).toBeNull()
    expect(photoDataUrl({ mime: 'image/png', base64: 'abc");background:url(x' })).toBeNull()
    expect(photoDataUrl({ mime: 'image/png', base64: '' })).toBeNull()
    expect(photoDataUrl(null)).toBeNull()
  })
})

describe('isValidRejectReason', () => {
  it('去除空白後須為 1 至 100 字', () => {
    expect(isValidRejectReason('  照片模糊  ')).toBe(true)
    expect(isValidRejectReason('   ')).toBe(false)
    expect(isValidRejectReason('字'.repeat(100))).toBe(true)
    expect(isValidRejectReason('字'.repeat(101))).toBe(false)
  })
})
