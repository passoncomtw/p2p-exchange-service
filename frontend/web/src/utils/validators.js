export const isEmail = (value) => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(value)
export const isStrongPassword = (value) => /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d).{10,}$/.test(value)
export const isTaxId = (value) => /^\d{8}$/.test(value)
export const isMobilePhone = (value) => /^09\d{8}$/.test(value)
