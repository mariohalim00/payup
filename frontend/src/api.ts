export type Account = {
  id: string
  name: string
  email: string
  emailVerified: boolean
  hasPassword: boolean
}

export type Passkey = {
  id: string
  name: string
  createdAt: string
  lastUsedAt: string | null
}

export type Ceremony = { ceremonyId: string; options: { publicKey: Record<string, unknown> } }

export type Member = {
  id: string
  name: string
  role?: string
  placeholder: boolean
}

export type Group = {
  id: string
  name: string
  currency: string
  ownerId: string
  currentMemberId: string
  closed: boolean
  members: Member[]
}

export type Payer = {
  memberId: string
  minorUnits: number
}

export type ItemAllocation = {
  description: string
  minorUnits: number
  memberIds: string[]
}

export type SplitMethod = "equal" | "exact" | "percentage" | "items"

export type ExpenseInput = {
  description: string
  amountMinor: number
  expenseDate: string
  payers: Payer[]
  participantIds: string[]
  splitMethod: SplitMethod
  exactShares?: number[]
  percentages?: number[]
  items?: ItemAllocation[]
  version?: number
}

export type Expense = ExpenseInput & {
  id: string
  currency: string
  createdBy: string
  splitData: {
    participantIds?: string[]
    exactShares?: number[]
    percentages?: number[]
    items?: ItemAllocation[]
  }
  version: number
  shares: Payer[]
}

export type Transfer = {
  from: string
  to: string
  minorUnits: number
}

export type Settlement = {
  id: string
  fromMemberId: string
  fromName: string
  toMemberId: string
  toName: string
  minorUnits: number
  currency: string
  cancelled: boolean
  createdAt: string
}

export type ReceiptDraft = {
  id: string
  fileName: string
  ocrText: string
  suggestedDescription: string
  suggestedAmountMinor: number
  items: ReceiptItemSuggestion[]
  /** "vlm" = AI scan, "tesseract" = basic fallback scan, "" = older drafts. */
  engine: "vlm" | "tesseract" | ""
  detectedCurrency?: string
  status: "review" | "used"
  createdAt: string
}

export type ReceiptItemSuggestion = {
  description: string
  amountMinor: number
}

const API_URL = import.meta.env.VITE_API_URL ?? "http://localhost:8080"
export { API_URL }

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  if (init?.body && !(init.body instanceof FormData)) {
    headers.set("Content-Type", "application/json")
  }
  const response = await fetch(`${API_URL}${path}`, {
    ...init,
    headers,
    credentials: "include",
  })
  if (!response.ok) {
    const body: unknown = await response.json().catch(() => null)
    const message =
      typeof body === "object" && body !== null && "error" in body && typeof body.error === "string"
        ? body.error
        : "Request failed"
    throw new Error(message)
  }
  return response.json() as Promise<T>
}

export const api = {
  me: () => request<Account>("/api/v1/auth/me"),
  requestMagicLink: (email: string, returnTo: string) =>
    request<{ status: string; developmentLink?: string }>("/api/v1/auth/magic-links", {
      method: "POST",
      body: JSON.stringify({ email, returnTo }),
    }),
  verifyMagicLink: (token: string) =>
    request<{ status: string; credentialsReset: boolean }>("/api/v1/auth/verify", {
      method: "POST",
      body: JSON.stringify({ token }),
    }),
  signup: (body: { name: string; email: string; password: string }) =>
    request<Account>("/api/v1/auth/signup", { method: "POST", body: JSON.stringify(body) }),
  login: (body: { email: string; password: string }) =>
    request<Account>("/api/v1/auth/login", { method: "POST", body: JSON.stringify(body) }),
  setPassword: (body: { currentPassword?: string; newPassword: string }) =>
    request<{ status: string }>("/api/v1/auth/password", { method: "PUT", body: JSON.stringify(body) }),
  passkeys: () => request<Passkey[]>("/api/v1/auth/passkeys"),
  beginPasskeySignup: (body: { name: string; email: string }) =>
    request<Ceremony>("/api/v1/auth/passkeys/signup/begin", { method: "POST", body: JSON.stringify(body) }),
  finishPasskeySignup: (ceremonyId: string, credential: unknown) =>
    request<Account>(`/api/v1/auth/passkeys/signup/finish?ceremony=${encodeURIComponent(ceremonyId)}`, { method: "POST", body: JSON.stringify(credential) }),
  beginPasskeyLogin: () => request<Ceremony>("/api/v1/auth/passkeys/login/begin", { method: "POST" }),
  finishPasskeyLogin: (ceremonyId: string, credential: unknown) =>
    request<Account>(`/api/v1/auth/passkeys/login/finish?ceremony=${encodeURIComponent(ceremonyId)}`, { method: "POST", body: JSON.stringify(credential) }),
  beginPasskeyRegistration: () => request<Ceremony>("/api/v1/auth/passkeys/register/begin", { method: "POST" }),
  finishPasskeyRegistration: (ceremonyId: string, credential: unknown) =>
    request<{ status: string }>(`/api/v1/auth/passkeys/register/finish?ceremony=${encodeURIComponent(ceremonyId)}`, { method: "POST", body: JSON.stringify(credential) }),
  deletePasskey: (id: string) => request<{ status: string }>(`/api/v1/auth/passkeys/${encodeURIComponent(id)}`, { method: "DELETE" }),
  logout: () => request<{ status: string }>("/api/v1/auth/logout", { method: "POST" }),
  groups: () => request<Group[]>("/api/v1/groups"),
  createGroup: (body: { name: string; currency: string; memberNames: string[] }) =>
    request<Group>("/api/v1/groups", { method: "POST", body: JSON.stringify(body) }),
  updateGroupCurrency: (groupId: string, currency: string) =>
    request<{ currency: string }>(`/api/v1/groups/${groupId}/currency`, {
      method: "PATCH",
      body: JSON.stringify({ currency }),
    }),
  deleteGroup: (groupId: string) =>
    request<{ status: string }>(`/api/v1/groups/${groupId}`, { method: "DELETE" }),
  acceptInvite: (token: string) =>
    request<Group>(`/api/v1/invites/${encodeURIComponent(token)}/accept`, { method: "POST" }),
  createInvite: (groupId: string, body: { email?: string; placeholderMemberId?: string }) =>
    request<{ inviteUrl: string }>(`/api/v1/groups/${groupId}/invites`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  expenses: (groupId: string) => request<Expense[]>(`/api/v1/groups/${groupId}/expenses`),
  createExpense: (groupId: string, body: ExpenseInput) =>
    request<Expense>(`/api/v1/groups/${groupId}/expenses`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  updateExpense: (groupId: string, expenseId: string, body: ExpenseInput) =>
    request<Expense>(`/api/v1/groups/${groupId}/expenses/${expenseId}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  balances: (groupId: string) => request<Record<string, number>>(`/api/v1/groups/${groupId}/balances`),
  reimbursements: (groupId: string) => request<Transfer[]>(`/api/v1/groups/${groupId}/reimbursements`),
  settlements: (groupId: string) => request<Settlement[]>(`/api/v1/groups/${groupId}/settlements`),
  createSettlement: (groupId: string, body: {
    fromMemberId: string
    toMemberId: string
    minorUnits: number
  }) => request<{ status: string }>(`/api/v1/groups/${groupId}/settlements`, {
    method: "POST",
    body: JSON.stringify(body),
  }),
  receiptDrafts: (groupId: string) =>
    request<ReceiptDraft[]>(`/api/v1/groups/${groupId}/receipt-drafts`),
  uploadReceipt: (groupId: string, file: File) => {
    const body = new FormData()
    body.append("receipt", file)
    return request<ReceiptDraft>(`/api/v1/groups/${groupId}/receipt-drafts`, {
      method: "POST",
      body,
    })
  },
  deleteReceiptDraft: (groupId: string, draftId: string) =>
    request<{ status: string }>(`/api/v1/groups/${groupId}/receipt-drafts/${draftId}`, {
      method: "DELETE",
    }),
  markReceiptUsed: (groupId: string, draftId: string) =>
    request<{ status: string }>(`/api/v1/groups/${groupId}/receipt-drafts/${draftId}/used`, {
      method: "POST",
    }),
}
