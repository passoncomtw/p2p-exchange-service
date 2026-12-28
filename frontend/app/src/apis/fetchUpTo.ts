/** 後端單次最多回傳的筆數；超過時部分 API 會改回預設的 20 筆 */
export const MAX_PAGE_SIZE = 100;
const MAX_ATTEMPTS = 3;

interface Page<T> {
  list: T[];
  total: number;
}

/**
 * 讀取最多 limit 筆，超過單次上限時分批讀取再合併。
 * 分批期間若有新增資料，後面的批次會位移而重複，因此各批 total 不一致時重新讀取。
 */
export async function fetchUpTo<T>(
  limit: number,
  offset: number,
  fetchPage: (limit: number, offset: number) => Promise<Page<T>>,
): Promise<Page<T>> {
  if (limit <= MAX_PAGE_SIZE) return fetchPage(limit, offset);

  const fetchOnce = async () => {
    const first = await fetchPage(MAX_PAGE_SIZE, offset);
    const wanted = Math.min(limit, first.total - offset);
    const rest: Promise<Page<T>>[] = [];
    for (let loaded = MAX_PAGE_SIZE; loaded < wanted; loaded += MAX_PAGE_SIZE) {
      rest.push(fetchPage(Math.min(MAX_PAGE_SIZE, wanted - loaded), offset + loaded));
    }
    return [first, ...(await Promise.all(rest))];
  };

  let pages = await fetchOnce();
  const isConsistent = () => pages.every(({ total }) => total === pages[0].total);
  for (let attempt = 1; attempt < MAX_ATTEMPTS && !isConsistent(); attempt += 1) {
    pages = await fetchOnce();
  }
  return { list: pages.flatMap(({ list }) => list ?? []), total: pages[0].total };
}

/**
 * 讀取最多 limit 筆，供不回傳 total 的 API 使用：逐批讀取，直到某一批未取滿。
 * 分批期間新增的資料會讓後面的批次位移而重複，因此以 id 去除重複。
 */
export async function fetchUntilExhausted<T extends { id: number }>(
  limit: number,
  fetchPage: (limit: number, offset: number) => Promise<T[]>,
): Promise<T[]> {
  const itemsById = new Map<number, T>();
  for (let offset = 0; offset < limit; offset += MAX_PAGE_SIZE) {
    const pageSize = Math.min(MAX_PAGE_SIZE, limit - offset);
    const page = await fetchPage(pageSize, offset);
    page.forEach((item) => {
      if (!itemsById.has(item.id)) itemsById.set(item.id, item);
    });
    if (page.length < pageSize) break;
  }
  return [...itemsById.values()];
}
