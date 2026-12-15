import type { Ceremony } from "./api"

type Json = Record<string, unknown>

function fromBase64Url(value: string) {
  const padded = value.replace(/-/g, "+").replace(/_/g, "/").padEnd(Math.ceil(value.length / 4) * 4, "=")
  return Uint8Array.from(atob(padded), (char) => char.charCodeAt(0)).buffer
}

function toBase64Url(buffer: ArrayBuffer | null) {
  if (!buffer) return undefined
  return btoa(String.fromCharCode(...new Uint8Array(buffer))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "")
}

const decodeDescriptors = (list: unknown) =>
  Array.isArray(list) ? list.map((item: Json) => ({ ...item, id: fromBase64Url(item.id as string) })) : undefined

export const passkeysSupported = () => typeof window !== "undefined" && "PublicKeyCredential" in window

// parseCreationOptionsFromJSON / toJSON are newer; the fallbacks below do the same by hand.
export async function createPasskey(ceremony: Ceremony) {
  const options = ceremony.options.publicKey as Json
  const publicKey: PublicKeyCredentialCreationOptions =
    "parseCreationOptionsFromJSON" in PublicKeyCredential
      ? PublicKeyCredential.parseCreationOptionsFromJSON(options as never)
      : ({
          ...options,
          challenge: fromBase64Url(options.challenge as string),
          user: { ...(options.user as Json), id: fromBase64Url((options.user as Json).id as string) },
          excludeCredentials: decodeDescriptors(options.excludeCredentials),
        } as unknown as PublicKeyCredentialCreationOptions)
  const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null
  if (!credential) throw new Error("Passkey creation was cancelled.")
  if (typeof credential.toJSON === "function") return credential.toJSON()
  const response = credential.response as AuthenticatorAttestationResponse
  return {
    id: credential.id,
    rawId: toBase64Url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment,
    clientExtensionResults: credential.getClientExtensionResults(),
    response: {
      clientDataJSON: toBase64Url(response.clientDataJSON),
      attestationObject: toBase64Url(response.attestationObject),
      transports: response.getTransports?.() ?? [],
    },
  }
}

export async function getPasskey(ceremony: Ceremony) {
  const options = ceremony.options.publicKey as Json
  const publicKey: PublicKeyCredentialRequestOptions =
    "parseRequestOptionsFromJSON" in PublicKeyCredential
      ? PublicKeyCredential.parseRequestOptionsFromJSON(options as never)
      : ({
          ...options,
          challenge: fromBase64Url(options.challenge as string),
          allowCredentials: decodeDescriptors(options.allowCredentials),
        } as unknown as PublicKeyCredentialRequestOptions)
  const credential = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null
  if (!credential) throw new Error("Passkey sign-in was cancelled.")
  if (typeof credential.toJSON === "function") return credential.toJSON()
  const response = credential.response as AuthenticatorAssertionResponse
  return {
    id: credential.id,
    rawId: toBase64Url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment,
    clientExtensionResults: credential.getClientExtensionResults(),
    response: {
      clientDataJSON: toBase64Url(response.clientDataJSON),
      authenticatorData: toBase64Url(response.authenticatorData),
      signature: toBase64Url(response.signature),
      userHandle: toBase64Url(response.userHandle),
    },
  }
}

export function passkeyErrorMessage(error: unknown) {
  if (error instanceof DOMException && (error.name === "NotAllowedError" || error.name === "AbortError")) {
    return "Passkey request was cancelled or timed out."
  }
  return error instanceof Error ? error.message : "Passkey request failed."
}
