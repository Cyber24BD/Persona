// Shared voice/audio helpers for Quick Capture transcription, Android native
// speech results and audio memos (Journal / Notes).

export const MAX_AUDIO_BYTES = 25 * 1024 * 1024;
export const MAX_RECORD_SECONDS = 120;

export interface AudioPayload {
  base64: string;
  mime: string;
  fileName: string;
  sizeBytes: number;
  durationSec?: number;
}

const AUDIO_EXT_BY_MIME: Record<string, string> = {
  "audio/webm": ".webm",
  "audio/ogg": ".ogg",
  "audio/wav": ".wav",
  "audio/x-wav": ".wav",
  "audio/mp4": ".m4a",
  "audio/m4a": ".m4a",
  "audio/mpeg": ".mp3",
  "audio/mp3": ".mp3",
};

const AUDIO_MIME_BY_EXT: Record<string, string> = {
  ".webm": "audio/webm",
  ".ogg": "audio/ogg",
  ".oga": "audio/ogg",
  ".opus": "audio/ogg",
  ".wav": "audio/wav",
  ".mp4": "audio/mp4",
  ".m4a": "audio/m4a",
  ".mp3": "audio/mpeg",
  ".mpeg": "audio/mpeg",
  ".mpga": "audio/mpeg",
};

export function normalizeAudioMime(mime: string | null | undefined): string {
  const raw = String(mime ?? "").trim().toLowerCase();
  const i = raw.indexOf(";");
  return (i >= 0 ? raw.slice(0, i) : raw).trim();
}

export function isAllowedAudioMime(mime: string | null | undefined): boolean {
  return normalizeAudioMime(mime) in AUDIO_EXT_BY_MIME;
}

export function audioMimeFromFileName(fileName: string | null | undefined): string {
  const name = String(fileName ?? "").trim().toLowerCase();
  const dot = name.lastIndexOf(".");
  if (dot < 0) return "";
  return AUDIO_MIME_BY_EXT[name.slice(dot)] ?? "";
}

export function resolveAudioMime(mime: string | null | undefined, fileName = ""): string {
  const norm = normalizeAudioMime(mime);
  if (norm in AUDIO_EXT_BY_MIME) return norm;
  if (norm === "" || norm === "application/octet-stream" || norm === "binary/octet-stream") {
    return audioMimeFromFileName(fileName);
  }
  return "";
}

export function isAudioMime(mime: string | null | undefined): boolean {
  return normalizeAudioMime(mime).startsWith("audio/");
}

export function isAudioAttachment(att: { mime?: string | null; fileName?: string | null }): boolean {
  return resolveAudioMime(att.mime, att.fileName ?? "") !== "";
}

export function extensionForAudioMime(mime: string): string {
  const norm = resolveAudioMime(mime);
  return AUDIO_EXT_BY_MIME[norm] ?? ".webm";
}

// --- Android native speech bridge -----------------------------------------

export function isAndroidNativeVoice(): boolean {
  if (typeof window === "undefined") return false;
  const voice = (window as any).personaVoice;
  return !!voice && typeof voice.start === "function";
}

export function startAndroidVoice(): boolean {
  try {
    const voice = (window as any).personaVoice;
    if (!voice || typeof voice.start !== "function") return false;
    voice.start();
    return true;
  } catch {
    return false;
  }
}

export function cancelAndroidVoice(): void {
  try {
    const voice = (window as any).personaVoice;
    if (voice && typeof voice.cancel === "function") voice.cancel();
  } catch {
    // Native bridge unavailable; nothing to cancel.
  }
}

// --- MediaRecorder MIME helpers -------------------------------------------

const RECORDER_MIME_CANDIDATES = [
  "audio/webm;codecs=opus",
  "audio/webm",
  "audio/mp4",
  "audio/ogg;codecs=opus",
  "audio/ogg",
  "audio/wav",
  "audio/mpeg",
];

export function pickRecorderMime(): string {
  if (typeof MediaRecorder === "undefined") return "";
  for (const candidate of RECORDER_MIME_CANDIDATES) {
    try {
      if (typeof MediaRecorder.isTypeSupported === "function" && MediaRecorder.isTypeSupported(candidate)) {
        return candidate;
      }
    } catch {
      // Ignore unsupported probes.
    }
  }
  return "";
}

export function recorderExtension(mime: string, fileName = ""): string {
  const fromFile = resolveAudioMime("", fileName);
  if (fromFile) return extensionForAudioMime(fromFile);
  const resolved = resolveAudioMime(mime);
  if (resolved) return extensionForAudioMime(resolved);
  return ".webm";
}

export function audioFileName(mime: string, prefix = "voice", sourceName = ""): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  const stamp = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
  return `${prefix}-${stamp}${recorderExtension(mime, sourceName)}`;
}

export function formatAudioTime(seconds: number): string {
  const total = Math.max(0, Math.round(Number.isFinite(seconds) ? seconds : 0));
  const mins = Math.floor(total / 60);
  const secs = total % 60;
  return `${mins}:${String(secs).padStart(2, "0")}`;
}

// --- Base64 <-> Blob/File helpers ------------------------------------------

const BASE64_CHUNK_CHARS = 4 * 1024 * 1024; // multiple of 4; ~3 MB decoded per chunk
// btoa() encodes one chunk independently and adds padding when the chunk length
// is not a multiple of 3. A 0x8000-byte chunk is 32768 % 3 == 2, which inserts
// padding mid-stream and corrupts every recording over 32 KB. Keep this a
// multiple of 3 (32766 bytes = 3 * 10922).
const BINARY_CHUNK_BYTES = 3 * 10922;

function bytesToBase64(bytes: Uint8Array): string {
  const parts: string[] = [];
  for (let i = 0; i < bytes.length; i += BINARY_CHUNK_BYTES) {
    const end = Math.min(bytes.length, i + BINARY_CHUNK_BYTES);
    let binary = "";
    for (let j = i; j < end; j++) binary += String.fromCharCode(bytes[j]);
    parts.push(btoa(binary));
  }
  return parts.join("");
}

export function blobToBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("Could not read the audio recording"));
    reader.onload = () => {
      try {
        const result = reader.result;
        if (!(result instanceof ArrayBuffer)) {
          reject(new Error("Could not read the audio recording"));
          return;
        }
        resolve(bytesToBase64(new Uint8Array(result)));
      } catch {
        reject(new Error("Could not read the audio recording"));
      }
    };
    // Reading bytes (instead of readAsDataURL) avoids keeping a second full
    // data-URL copy of a 25 MB recording in memory at the same time.
    reader.readAsArrayBuffer(blob);
  });
}

export function fileToBase64(file: File): Promise<string> {
  return blobToBase64(file);
}

export function base64ToBlob(base64: string, mime: string): Blob {
  let raw = String(base64 ?? "").trim();
  if (raw.startsWith("data:")) {
    const comma = raw.indexOf(",");
    if (comma >= 0) raw = raw.slice(comma + 1);
  }
  if (/\s/.test(raw)) raw = raw.replace(/\s+/g, "");
  const maxEncoded = Math.ceil((MAX_AUDIO_BYTES / 3) * 4) + 4;
  if (raw.length > maxEncoded) {
    throw new Error("The audio file is larger than the 25 MB limit.");
  }
  if (!raw) throw new Error("The audio data is not valid base64");
  const parts: BlobPart[] = [];
  for (let start = 0; start < raw.length; start += BASE64_CHUNK_CHARS) {
    const chunk = raw.slice(start, Math.min(raw.length, start + BASE64_CHUNK_CHARS));
    let binary: string;
    try {
      binary = atob(chunk);
    } catch {
      throw new Error("The audio data is not valid base64");
    }
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    parts.push(bytes);
  }
  return new Blob(parts, { type: normalizeAudioMime(mime) || "application/octet-stream" });
}

export function microphoneErrorMessage(err: unknown): string {
  const name = err && typeof err === "object" && "name" in err ? String((err as { name: unknown }).name) : "";
  switch (name) {
    case "NotAllowedError":
    case "PermissionDeniedError":
    case "SecurityError":
      return "Microphone permission was denied. Allow microphone access in your system or browser settings and try again.";
    case "NotFoundError":
    case "DevicesNotFoundError":
      return "No microphone was found. Connect a microphone or upload an audio file instead.";
    case "NotReadableError":
    case "TrackStartError":
      return "The microphone is unavailable or in use by another app. Close it and try again.";
    case "NotSupportedError":
    case "TypeError":
      return "Audio recording is not supported in this environment. Upload an audio file instead.";
    case "AbortError":
      return "Recording was interrupted.";
    default: {
      const message = err instanceof Error ? err.message : typeof err === "string" ? err : "";
      return message || "Could not start audio recording. Check microphone permissions or upload an audio file.";
    }
  }
}
