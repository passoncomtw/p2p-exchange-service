// 個別清單的列高與全域表格樣式不同時使用
export const bodyPaddingSx = (padding) => ({
  '& .MuiTable-root .MuiTableCell-body': { paddingTop: padding, paddingBottom: padding },
})
