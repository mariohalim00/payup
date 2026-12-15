import type { Ceremony } from "./api"

// Hides the passkey buttons on browsers without the WebAuthn JSON helpers (Baseline 2025).
export const passkeysSupported = () =>
  typeof window !== "undefined" && "PublicKeyCredential" in window && "parseCreationOptionsFromJSON" in PublicKeyCredential

export async function createPasskey(ceremony: Ceremony) {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(ceremony.options.publicKey as never)
  const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null
  if (!credential) throw new Error("Passkey creation was cancelled.")
  return credential.toJSON()
}

export async function getPasskey(ceremony: Ceremony) {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(ceremony.options.publicKey as never)
  const credential = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null
  if (!credential) throw new Error("Passkey sign-in was cancelled.")
  return credential.toJSON()
}

export function passkeyErrorMessage(error: unknown) {
  if (error instanceof DOMException && (error.name === "NotAllowedError" || error.name === "AbortError")) {
    return "Passkey request was cancelled or timed out."
  }
  return error instanceof Error ? error.message : "Passkey request failed."
}
