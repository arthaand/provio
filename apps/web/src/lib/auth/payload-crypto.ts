// Browser-to-Backend Auth Payload Encryption (compatible with Loopa's payloadcrypto protocol):
//
//   ephemeral ECDH P-256 -> HKDF-SHA256(salt = iv, info = "loopa-pin-payload-v1|<kid>") -> AES-256-GCM
//   AAD = "v1|<kid>|<epk>|<iv>|<ts>", envelope = { enc_v, kid, epk, iv, ts, ct }
//
// Every login and password-change request uses a fresh single-use ephemeral keypair so
// plaintext credentials never appear in DevTools Network payloads, Next.js proxy buffers, or logs.

import { ApiError, api } from "@/lib/api/client";

const ENC_VERSION = "v1";
const KEY_CACHE_TTL_MS = 10 * 60 * 1000;

export type AuthPublicKeySpec = {
  enc_v: string;
  kid: string;
  public_key: string;
};

export type EncryptedPayloadEnvelope = {
  enc_v: string;
  kid: string;
  epk: string;
  iv: string;
  ts: number;
  ct: string;
};

type CachedKeyEntry = {
  spec: AuthPublicKeySpec;
  publicKey: CryptoKey;
  expiresAt: number;
};

let cachedAuthKey: CachedKeyEntry | null = null;

function base64UrlToUint8Array(b64url: string): Uint8Array<ArrayBuffer> {
  const raw = String(b64url || "").trim();
  const padded = raw
    .replace(/-/g, "+")
    .replace(/_/g, "/")
    .padEnd(Math.ceil(raw.length / 4) * 4, "=");
  const binary = atob(padded);
  const buf = new ArrayBuffer(binary.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
  return out;
}

function uint8ArrayToBase64Url(bytes: Uint8Array): string {
  let binary = "";
  for (let i = 0; i < bytes.length; i++) binary += String.fromCharCode(bytes[i]);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function getSubtleCrypto(): SubtleCrypto {
  const subtle = globalThis.crypto?.subtle;
  if (!subtle) {
    throw new Error("Browser ini tidak mendukung Web Crypto API (gunakan localhost atau HTTPS).");
  }
  return subtle;
}

async function importServerPublicKey(spec: AuthPublicKeySpec): Promise<CachedKeyEntry> {
  if (!spec || spec.enc_v !== ENC_VERSION || !spec.kid || !spec.public_key) {
    throw new Error("Spesifikasi kunci enkripsi keamanan server tidak valid.");
  }
  const subtle = getSubtleCrypto();
  const pubBytes = base64UrlToUint8Array(spec.public_key);
  if (pubBytes.length !== 65 || pubBytes[0] !== 0x04) {
    throw new Error("Format kunci publik P-256 server tidak valid.");
  }
  const publicKey = await subtle.importKey(
    "raw",
    pubBytes,
    { name: "ECDH", namedCurve: "P-256" },
    false,
    [],
  );
  return { spec, publicKey, expiresAt: Date.now() + KEY_CACHE_TTL_MS };
}

async function resolveAuthEncryptionKey(forceRefresh = false): Promise<CachedKeyEntry> {
  if (!forceRefresh && cachedAuthKey && cachedAuthKey.expiresAt > Date.now()) {
    return cachedAuthKey;
  }
  const res = await api<{ data: AuthPublicKeySpec }>("/auth/encryption-key", { method: "GET" });
  if (!res?.data?.kid) {
    throw new Error("Gagal menyiapkan kunci enkripsi keamanan. Periksa koneksi lalu coba lagi.");
  }
  cachedAuthKey = await importServerPublicKey(res.data);
  return cachedAuthKey;
}

export async function encryptAuthPayloadEnvelope(
  plainPayload: Record<string, unknown>,
  forceRefreshKey = false,
): Promise<EncryptedPayloadEnvelope> {
  const subtle = getSubtleCrypto();
  const { spec, publicKey } = await resolveAuthEncryptionKey(forceRefreshKey);

  const ephKeyPair = await subtle.generateKey(
    { name: "ECDH", namedCurve: "P-256" },
    true,
    ["deriveBits"],
  );
  const epkBytes = new Uint8Array(await subtle.exportKey("raw", ephKeyPair.publicKey));
  const ivBuf = new ArrayBuffer(12);
  const ivBytes = globalThis.crypto.getRandomValues(new Uint8Array(ivBuf));

  const sharedBits = await subtle.deriveBits(
    { name: "ECDH", public: publicKey },
    ephKeyPair.privateKey,
    256,
  );

  const enc = new TextEncoder();
  const hkdfBaseKey = await subtle.importKey("raw", sharedBits, "HKDF", false, ["deriveKey"]);
  const infoBytes = enc.encode(`loopa-pin-payload-v1|${spec.kid}`);
  const aesKey = await subtle.deriveKey(
    {
      name: "HKDF",
      hash: "SHA-256",
      salt: ivBytes,
      info: infoBytes,
    },
    hkdfBaseKey,
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt"],
  );

  const epk = uint8ArrayToBase64Url(epkBytes);
  const iv = uint8ArrayToBase64Url(ivBytes);
  const ts = Math.floor(Date.now() / 1000);
  const aad = enc.encode(`${ENC_VERSION}|${spec.kid}|${epk}|${iv}|${ts}`);
  const plaintextBytes = enc.encode(JSON.stringify(plainPayload ?? {}));

  const ciphertextBuf = await subtle.encrypt(
    {
      name: "AES-GCM",
      iv: ivBytes,
      additionalData: aad,
      tagLength: 128,
    },
    aesKey,
    plaintextBytes,
  );

  return {
    enc_v: ENC_VERSION,
    kid: spec.kid,
    epk,
    iv,
    ts,
    ct: uint8ArrayToBase64Url(new Uint8Array(ciphertextBuf)),
  };
}

/**
 * Encrypts `body` using a single-use ECDH P-256 + AES-256-GCM envelope and sends it
 * to `path` with `X-Sentrix-Client: web`. Automatically refreshes the server key and
 * retries once if the server rotated keys (`auth_payload_key_mismatch`).
 */
export async function sendEncryptedAuthRequest<T = unknown>(
  path: string,
  body: Record<string, unknown>,
  method: "POST" | "PUT" = "POST",
): Promise<T> {
  let envelope = await encryptAuthPayloadEnvelope(body, false);
  try {
    return await api<T>(path, {
      method,
      body: envelope,
      headers: { "X-Sentrix-Client": "web" },
    });
  } catch (err) {
    if (err instanceof ApiError && err.code === "auth_payload_key_mismatch") {
      envelope = await encryptAuthPayloadEnvelope(body, true);
      return api<T>(path, {
        method,
        body: envelope,
        headers: { "X-Sentrix-Client": "web" },
      });
    }
    throw err;
  }
}
