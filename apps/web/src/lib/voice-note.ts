// Voice notes: the composer's record button, minus the component.
//
// A voice note is an ordinary message with one audio upload. The server requires a
// message body, so the note carries a short one that also reads well in a
// notification and in clients that cannot play audio inline.

/** Recording stops and sends itself at this length. */
export const VOICE_NOTE_MAX_MS = 10 * 60 * 1000;
/** A press shorter than this is a tap: recording stays on until Send or Cancel. */
export const VOICE_HOLD_MS = 350;
/** Dragging this far left while holding discards the recording. */
export const VOICE_CANCEL_PX = 80;

export type VoiceRecording = { file: File; durationMS: number };

/** What letting go of the record button does. */
export type VoiceRelease = "send" | "lock" | "cancel";

export function voiceReleaseAction(heldMS: number, dragX: number): VoiceRelease {
  if (dragX <= -VOICE_CANCEL_PX) return "cancel";
  return heldMS >= VOICE_HOLD_MS ? "send" : "lock";
}

// Opus in WebM is what Chromium and Firefox record; Safari records AAC in MP4.
const MIME_CANDIDATES = [
  "audio/webm;codecs=opus",
  "audio/mp4",
  "audio/ogg;codecs=opus",
  "audio/webm",
];

/** The first container the browser can record, or "" to leave the choice to it. */
export function pickVoiceMimeType(isSupported: (type: string) => boolean): string {
  return MIME_CANDIDATES.find((type) => isSupported(type)) ?? "";
}

/** The bare media type: the upload's content type must not carry codec parameters. */
export function voiceNoteContentType(mimeType: string): string {
  const base = mimeType.split(";")[0].trim().toLowerCase();
  return base.startsWith("audio/") ? base : "audio/webm";
}

export function voiceNoteExtension(mimeType: string): string {
  switch (voiceNoteContentType(mimeType)) {
    case "audio/mp4":
    case "audio/x-m4a":
    case "audio/aac":
      return "m4a";
    case "audio/ogg":
      return "ogg";
    case "audio/mpeg":
      return "mp3";
    case "audio/wav":
    case "audio/x-wav":
      return "wav";
    default:
      return "webm";
  }
}

export function voiceNoteFilename(mimeType: string, at: Date): string {
  const pad = (value: number) => String(value).padStart(2, "0");
  const day = `${at.getFullYear()}${pad(at.getMonth() + 1)}${pad(at.getDate())}`;
  const time = `${pad(at.getHours())}${pad(at.getMinutes())}${pad(at.getSeconds())}`;
  return `voice-note-${day}-${time}.${voiceNoteExtension(mimeType)}`;
}

export function formatVoiceDuration(ms: number): string {
  const total = Math.max(0, Math.round(ms / 1000));
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
}

export function voiceNoteBody(durationMS: number): string {
  return `Voice note (${formatVoiceDuration(durationMS)})`;
}

/** A sentence for the composer notice when recording could not start. */
export function voiceErrorMessage(error: unknown): string {
  const name = error instanceof Error ? error.name : "";
  if (name === "NotAllowedError" || name === "SecurityError") {
    return "Microphone access is blocked. Allow it for this site in the browser's settings to record a voice note.";
  }
  if (name === "NotFoundError" || name === "OverconstrainedError")
    return "No microphone was found.";
  if (name === "NotReadableError") return "The microphone is in use by another app.";
  return "Could not start recording.";
}
