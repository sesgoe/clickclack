import test from "node:test";
import assert from "node:assert/strict";
import {
  VOICE_CANCEL_PX,
  VOICE_HOLD_MS,
  formatVoiceDuration,
  pickVoiceMimeType,
  voiceErrorMessage,
  voiceNoteBody,
  voiceNoteContentType,
  voiceNoteFilename,
  voiceReleaseAction,
} from "./voice-note.ts";
import { startVoiceRecording, type VoiceRecorderDeps } from "./voice-recorder.ts";

test("letting go after a hold sends, after a tap keeps recording, after a slide left discards", () => {
  assert.equal(voiceReleaseAction(VOICE_HOLD_MS, 0), "send");
  assert.equal(voiceReleaseAction(VOICE_HOLD_MS - 1, 0), "lock");
  assert.equal(voiceReleaseAction(5000, -VOICE_CANCEL_PX), "cancel");
  assert.equal(voiceReleaseAction(5000, -VOICE_CANCEL_PX + 1), "send");
  assert.equal(voiceReleaseAction(10, -VOICE_CANCEL_PX), "cancel");
});

test("the recording container is the first one the browser supports", () => {
  assert.equal(
    pickVoiceMimeType(() => true),
    "audio/webm;codecs=opus",
  );
  assert.equal(
    pickVoiceMimeType((type) => type === "audio/mp4"),
    "audio/mp4",
  );
  assert.equal(
    pickVoiceMimeType(() => false),
    "",
  );
});

test("a note's content type drops codec parameters and its name follows the container", () => {
  const at = new Date(2026, 10, 21, 9, 5, 7);
  assert.equal(voiceNoteContentType("audio/webm;codecs=opus"), "audio/webm");
  assert.equal(voiceNoteContentType(""), "audio/webm");
  assert.equal(voiceNoteContentType("video/webm"), "audio/webm");
  assert.equal(voiceNoteFilename("audio/webm;codecs=opus", at), "voice-note-20261121-090507.webm");
  assert.equal(voiceNoteFilename("audio/mp4", at), "voice-note-20261121-090507.m4a");
  assert.equal(voiceNoteFilename("audio/ogg;codecs=opus", at), "voice-note-20261121-090507.ogg");
});

test("durations read as minutes and seconds, and the message body names the length", () => {
  assert.equal(formatVoiceDuration(0), "0:00");
  assert.equal(formatVoiceDuration(7400), "0:07");
  assert.equal(formatVoiceDuration(61_000), "1:01");
  assert.equal(formatVoiceDuration(-5), "0:00");
  assert.equal(voiceNoteBody(7400), "Voice note (0:07)");
});

test("a refused microphone is explained in words a person can act on", () => {
  const named = (name: string) => Object.assign(new Error("x"), { name });
  assert.match(voiceErrorMessage(named("NotAllowedError")), /blocked/);
  assert.match(voiceErrorMessage(named("NotFoundError")), /No microphone/);
  assert.match(voiceErrorMessage(named("NotReadableError")), /in use/);
  assert.equal(voiceErrorMessage("boom"), "Could not start recording.");
});

type FakeRecorder = {
  mimeType: string;
  state: string;
  ondataavailable: ((event: { data: Blob }) => void) | null;
  onstop: (() => void) | null;
  onerror: ((event: unknown) => void) | null;
  start(): void;
  stop(): void;
};

function fakeDeps(options: { chunks?: string[]; mimeType?: string } = {}) {
  let clock = 1000;
  let tracksStopped = 0;
  const recorder: FakeRecorder = {
    mimeType: options.mimeType ?? "audio/webm;codecs=opus",
    state: "inactive",
    ondataavailable: null,
    onstop: null,
    onerror: null,
    start() {
      this.state = "recording";
    },
    stop() {
      this.state = "inactive";
      for (const chunk of options.chunks ?? ["abc", "de"]) {
        this.ondataavailable?.({ data: new Blob([chunk]) });
      }
      this.onstop?.();
    },
  };
  const deps: VoiceRecorderDeps = {
    getUserMedia: async () => ({ getTracks: () => [{ stop: () => void tracksStopped++ }] }),
    createRecorder: () => recorder,
    isTypeSupported: () => true,
    now: () => clock,
    wallClock: () => new Date(2026, 10, 21, 9, 5, 7),
  };
  return {
    deps,
    recorder,
    advance: (ms: number) => void (clock += ms),
    tracksStopped: () => tracksStopped,
  };
}

test("finishing a recording yields one audio file with its length and frees the microphone", async () => {
  const fake = fakeDeps();
  const active = await startVoiceRecording(fake.deps);
  assert.equal(fake.recorder.state, "recording");
  fake.advance(2500);
  assert.equal(active.elapsedMS(), 2500);
  const note = await active.finish();
  assert.equal(note.durationMS, 2500);
  assert.equal(note.file.name, "voice-note-20261121-090507.webm");
  assert.equal(note.file.type, "audio/webm");
  assert.equal(await note.file.text(), "abcde");
  assert.equal(fake.tracksStopped(), 1);
  await assert.rejects(active.finish(), /already ended/);
});

test("cancelling throws the audio away and frees the microphone", async () => {
  const fake = fakeDeps();
  const active = await startVoiceRecording(fake.deps);
  active.cancel();
  assert.equal(fake.recorder.state, "inactive");
  assert.equal(fake.tracksStopped(), 1);
  active.cancel();
  assert.equal(fake.tracksStopped(), 1);
  await assert.rejects(active.finish(), /already ended/);
});

test("a recording with no audio is an error, not an empty message", async () => {
  const fake = fakeDeps({ chunks: [] });
  const active = await startVoiceRecording(fake.deps);
  await assert.rejects(active.finish(), /empty/);
  assert.equal(fake.tracksStopped(), 1);
});

test("a recorder that cannot start frees the microphone it was given", async () => {
  const fake = fakeDeps();
  fake.deps.createRecorder = () => {
    throw new Error("unsupported");
  };
  await assert.rejects(startVoiceRecording(fake.deps), /unsupported/);
  assert.equal(fake.tracksStopped(), 1);
});

test("a refused microphone rejects before anything records", async () => {
  const fake = fakeDeps();
  fake.deps.getUserMedia = async () => {
    throw Object.assign(new Error("denied"), { name: "NotAllowedError" });
  };
  await assert.rejects(startVoiceRecording(fake.deps), /denied/);
  assert.equal(fake.recorder.state, "inactive");
});
