// A profile photo is shown at 52 pixels at most. 256 keeps it sharp on a
// dense screen and makes the upload a few tens of kilobytes.
export const AVATAR_SIZE = 256;

const UPLOADED_AVATAR = /^\/api\/users\/usr_[0-9a-z]+\/avatar\?v=[0-9a-f]{12}$/;

// isUploadedAvatarURL tells a photo this server stores from a pasted URL. The
// server's own path means nothing to a person, so the form keeps it out of
// the URL field.
export function isUploadedAvatarURL(url: string | null | undefined): boolean {
  return UPLOADED_AVATAR.test(url ?? "");
}

export type AvatarCrop = { sx: number; sy: number; side: number };

// avatarCrop picks the largest centered square: avatars are drawn round, so
// the middle of a photo is the part worth keeping.
export function avatarCrop(width: number, height: number): AvatarCrop {
  const side = Math.max(0, Math.floor(Math.min(width, height)));
  return {
    sx: Math.floor((width - side) / 2),
    sy: Math.floor((height - side) / 2),
    side,
  };
}

// prepareAvatarImage turns any picture the browser can open into a square
// JPEG of AVATAR_SIZE. JPEG has no transparency, so a see-through picture
// gets a white background.
export async function prepareAvatarImage(file: Blob): Promise<Blob> {
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
  } catch {
    throw new Error("That file isn't a picture this browser can open.");
  }
  try {
    const { sx, sy, side } = avatarCrop(bitmap.width, bitmap.height);
    const canvas = document.createElement("canvas");
    canvas.width = AVATAR_SIZE;
    canvas.height = AVATAR_SIZE;
    const context = canvas.getContext("2d");
    if (!context || side === 0) throw new Error("That picture couldn't be resized.");
    context.fillStyle = "#ffffff";
    context.fillRect(0, 0, AVATAR_SIZE, AVATAR_SIZE);
    context.imageSmoothingQuality = "high";
    context.drawImage(bitmap, sx, sy, side, side, 0, 0, AVATAR_SIZE, AVATAR_SIZE);
    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob(resolve, "image/jpeg", 0.9),
    );
    if (!blob) throw new Error("That picture couldn't be resized.");
    return blob;
  } finally {
    bitmap.close();
  }
}
