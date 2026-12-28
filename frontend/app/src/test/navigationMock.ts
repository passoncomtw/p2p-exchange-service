/** 取代 @react-navigation/native 的導覽物件；每個測試前由 jestSetup 重置 */
export const navigation = {
  navigate: jest.fn(),
  goBack: jest.fn(),
  popTo: jest.fn(),
  setParams: jest.fn(),
};

export const route: { params: Record<string, unknown> | undefined } = { params: undefined };

export function resetNavigation() {
  Object.values(navigation).forEach((fn) => fn.mockReset());
  route.params = undefined;
}
