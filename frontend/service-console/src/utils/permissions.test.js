import { PERMISSIONS, ROLES } from 'src/screens/AdminListScreen/roles'
import { canForceCancelListing, canForceCancelOrder, canOperate, canView, levelOf } from 'src/utils/permissions'

describe('utils/permissions', () => {
  it.each(PERMISSIONS.flatMap(([module, ...levels]) => ROLES.map((role, index) => [role, module, levels[index]])))(
    '%s 對 %s 為 %s',
    (role, module, level) => {
      expect(levelOf(role, module)).toBe(level)
      expect(canView(role, module)).toBe(level !== 'none')
      expect(canOperate(role, module)).toBe(level === 'full')
    },
  )

  it.each([
    [null, 'dashboard'],
    [undefined, 'orders'],
    ['admin', 'admins'],
    ['super', 'unknown-module'],
  ])('未知角色或模組（%s / %s）一律無權限', (role, module) => {
    expect(levelOf(role, module)).toBe('none')
    expect(canView(role, module)).toBe(false)
  })
})

describe('強制取消與強制下架', () => {
  it.each([['super', true, true], ['cs', true, false], ['finance', false, false]])('%s：訂單 %s、掛單 %s', (role, order, listing) => {
    expect(canForceCancelOrder(role)).toBe(order)
    expect(canForceCancelListing(role)).toBe(listing)
  })
})
