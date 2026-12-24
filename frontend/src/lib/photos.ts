/** The server's limit of photos on one transaction. */
export const MAX_PHOTOS = 3;

/** The largest file the server accepts. */
export const MAX_PHOTO_BYTES = 8 * 1024 * 1024;

/** About 2000 x 1500, like the server: the area is limited, so long receipts stay readable. */
const MAX_PIXELS = 3_000_000;
const JPEG_QUALITY = 0.85;
/** What the server can open by itself. */
const SERVER_TYPES = ['image/jpeg', 'image/png', 'image/webp'];

/** A photo chosen in a form, not sent yet. */
export interface PendingPhoto {
  file: File;
  /** Address of the preview; must be released with URL.revokeObjectURL. */
  url: string;
  /** It came from scanning a receipt, so the next scan replaces it. */
  receipt: boolean;
}

/** The size at which a photo has at most MAX_PIXELS, keeping its shape. Small photos stay as they are. */
export function shrunkSize(width: number, height: number): { width: number; height: number } {
  const scale = Math.min(1, Math.sqrt(MAX_PIXELS / (width * height)));
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)) };
}

/**
 * Makes a photo small enough to send quickly, and turns formats only this device can read, such as
 * iPhone's HEIC, into JPEG. Returns null when the photo cannot be used at all.
 */
export async function shrinkPhoto(file: File): Promise<File | null> {
  const original = SERVER_TYPES.includes(file.type) && file.size <= MAX_PHOTO_BYTES ? file : null;
  try {
    const image = await createImageBitmap(file);
    const canvas = document.createElement('canvas');
    Object.assign(canvas, shrunkSize(image.width, image.height));
    const context = canvas.getContext('2d');
    if (context === null) {
      return original;
    }
    // JPEG has no transparency, which would turn black.
    context.fillStyle = '#fff';
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(image, 0, 0, canvas.width, canvas.height);
    image.close();
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/jpeg', JPEG_QUALITY));
    return blob === null ? original : new File([blob], 'photo.jpg', { type: 'image/jpeg' });
  } catch {
    return original;
  }
}
