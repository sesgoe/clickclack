// Records one voice note from the microphone. The browser pieces are injected so the
// start, finish and cancel paths can run under node:test with fakes.

import {
  pickVoiceMimeType,
  voiceNoteContentType,
  voiceNoteFilename,
  type VoiceRecording,
} from "./voice-note.ts";

type RecorderLike = {
  readonly mimeType: string;
  readonly state: string;
  ondataavailable: ((event: { data: Blob }) => void) | null;
  onstop: (() => void) | null;
  onerror: ((event: unknown) => void) | null;
  start(): void;
  stop(): void;
};

type StreamLike = { getTracks(): { stop(): void }[] };

export type VoiceRecorderDeps = {
  getUserMedia: () => Promise<StreamLike>;
  createRecorder: (stream: StreamLike, mimeType: string) => RecorderLike;
  isTypeSupported: (type: string) => boolean;
  now: () => number;
  wallClock: () => Date;
};

export type ActiveVoiceRecording = {
  /** Milliseconds recorded so far. */
  elapsedMS(): number;
  /** Stops, releases the microphone, and resolves with the note. */
  finish(): Promise<VoiceRecording>;
  /** Stops, releases the microphone, and throws the audio away. */
  cancel(): void;
};

export function voiceNotesSupported(): boolean {
  return (
    typeof navigator !== "undefined" &&
    typeof navigator.mediaDevices?.getUserMedia === "function" &&
    typeof MediaRecorder !== "undefined"
  );
}

function browserDeps(): VoiceRecorderDeps {
  return {
    getUserMedia: () => navigator.mediaDevices.getUserMedia({ audio: true }),
    createRecorder: (stream, mimeType) =>
      new MediaRecorder(
        stream as MediaStream,
        mimeType ? { mimeType } : undefined,
      ) as unknown as RecorderLike,
    isTypeSupported: (type) => MediaRecorder.isTypeSupported(type),
    now: () => performance.now(),
    wallClock: () => new Date(),
  };
}

/** Asks for the microphone and starts recording. Rejects when either fails. */
export async function startVoiceRecording(
  deps: VoiceRecorderDeps = browserDeps(),
): Promise<ActiveVoiceRecording> {
  const stream = await deps.getUserMedia();
  const release = () => {
    for (const track of stream.getTracks()) track.stop();
  };
  let recorder: RecorderLike;
  try {
    recorder = deps.createRecorder(stream, pickVoiceMimeType(deps.isTypeSupported));
  } catch (error) {
    release();
    throw error;
  }
  const chunks: Blob[] = [];
  const startedAt = deps.now();
  const startedWallClock = deps.wallClock();
  let done = false;
  recorder.ondataavailable = (event) => {
    if (event.data.size > 0) chunks.push(event.data);
  };
  try {
    recorder.start();
  } catch (error) {
    release();
    throw error;
  }

  return {
    elapsedMS: () => deps.now() - startedAt,
    finish() {
      if (done) return Promise.reject(new Error("voice recording already ended"));
      done = true;
      const durationMS = Math.round(deps.now() - startedAt);
      return new Promise<VoiceRecording>((resolve, reject) => {
        recorder.onerror = () => {
          release();
          reject(new Error("voice recording failed"));
        };
        recorder.onstop = () => {
          release();
          const mimeType = recorder.mimeType || chunks[0]?.type || "";
          const type = voiceNoteContentType(mimeType);
          const file = new File(chunks, voiceNoteFilename(mimeType, startedWallClock), { type });
          if (file.size === 0) reject(new Error("voice recording was empty"));
          else resolve({ file, durationMS });
        };
        recorder.stop();
      });
    },
    cancel() {
      if (done) return;
      done = true;
      recorder.ondataavailable = null;
      recorder.onstop = release;
      try {
        if (recorder.state !== "inactive") recorder.stop();
        else release();
      } catch {
        release();
      }
    },
  };
}
