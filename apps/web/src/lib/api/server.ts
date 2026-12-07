import "server-only";
import { cookies } from "next/headers";
import type { Me } from "./types";

const apiURL = process.env.SENTRIX_API_URL ?? "http://localhost:5001";

// getMe validates the session on the server by asking the Go API.
// Returns null when the session is missing, expired or revoked.
export async function getMe(): Promise<Me | null> {
  const store = await cookies();
  const session = store.get("sentrix_session")?.value;
  if (!session) return null;

  try {
    const res = await fetch(`${apiURL}/api/v1/me`, {
      headers: { Cookie: `sentrix_session=${session}`, Accept: "application/json" },
      cache: "no-store",
    });
    if (!res.ok) return null;
    return (await res.json()) as Me;
  } catch {
    return null;
  }
}

export type AuthProviders = { password: boolean; google: boolean };

// getAuthProviders tells the login page which sign-in methods the API enables.
export async function getAuthProviders(): Promise<AuthProviders> {
  try {
    const res = await fetch(`${apiURL}/api/v1/auth/providers`, { cache: "no-store" });
    if (!res.ok) return { password: true, google: false };
    return (await res.json()) as AuthProviders;
  } catch {
    return { password: true, google: false };
  }
}
