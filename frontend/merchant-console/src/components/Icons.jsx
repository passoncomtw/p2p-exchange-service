const Icon = ({ size, path, color = 'currentColor', children }) => (
  <svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="2" strokeLinecap="round">
    {children}
    <path d={path} />
  </svg>
)

export const MenuIcon = () => <Icon size={22} path="M4 6h16M4 12h16M4 18h16" />
export const CloseIcon = () => <Icon size={20} path="M6 6l12 12M18 6L6 18" />
export const SearchIcon = ({ color }) => <Icon size={18} color={color} path="M20 20l-3.5-3.5"><circle cx="11" cy="11" r="7" /></Icon>
