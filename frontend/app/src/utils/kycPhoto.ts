import * as ImagePicker from 'expo-image-picker';

export interface KycPhoto {
  /** 標準 base64、不含 data URL 前綴 */
  base64: string;
  mimeType: 'image/jpeg' | 'image/png';
}

export type KycPhotoSource = 'library' | 'camera';

// 後端限制單張解碼後 2 MiB
const MAX_PHOTO_BYTES = 2 * 1024 * 1024;

// 輸出的 base64 固定為 JPEG；壓縮以避免超過上限
const PICKER_OPTIONS: ImagePicker.ImagePickerOptions = {
  mediaTypes: ['images'],
  base64: true,
  quality: 0.4,
};

const decodedBytes = (base64: string) =>
  (base64.length / 4) * 3 - (base64.endsWith('==') ? 2 : base64.endsWith('=') ? 1 : 0);

/** 取得一張身分證照片；使用者取消回傳 null，其餘無法取得的情況丟出可直接顯示的訊息。 */
export async function pickKycPhoto(source: KycPhotoSource): Promise<KycPhoto | null> {
  if (source === 'camera') {
    const { granted } = await ImagePicker.requestCameraPermissionsAsync();
    if (!granted) throw new Error('未取得相機權限，請至系統設定開啟');
  }

  const launch = source === 'camera' ? ImagePicker.launchCameraAsync : ImagePicker.launchImageLibraryAsync;
  const result = await launch(PICKER_OPTIONS).catch(() => {
    throw new Error(source === 'camera' ? '無法開啟相機' : '無法開啟相簿');
  });
  if (result.canceled) return null;

  const base64 = result.assets[0]?.base64;
  if (!base64) throw new Error('無法讀取照片內容');
  if (decodedBytes(base64) > MAX_PHOTO_BYTES) throw new Error('照片超過 2 MB，請改用較小的照片');
  return { base64, mimeType: 'image/jpeg' };
}
