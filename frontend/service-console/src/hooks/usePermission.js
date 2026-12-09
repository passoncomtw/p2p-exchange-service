import { useSelector } from 'react-redux'
import { LEVEL, levelOf } from 'src/utils/permissions'

export const selectRole = (state) => state.auth.role

// 回傳目前登入角色對模組的權限等級；module 為 null 表示不受角色限制（例如「我的」）
export function usePermission(module) {
  const role = useSelector(selectRole)
  if (module === null) return LEVEL.full
  return levelOf(role, module)
}
