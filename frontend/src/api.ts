export type Member = {
  id: string
  name: string
  role?: string
}

export type Group = {
  id: string
  name: string
  currency: string
  ownerId: string
  closed: boolean
  members: Member[]
}

export type Payer = {
  memberId: string
  minorUnits: number
}

export type Expense = {
  id: string
  description: string
  amountMinor: number
  currency: string
  expenseDate: string
  payers: Payer[]
  shares: Array<{ memberId: string; minorUnits: number }>
}

export type Transfer = {
  From: string
  To: string
  MinorUnits: number
}

const API_URL = import.meta.env.VITE_API_URL ?? "http://localhost:8080"

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_URL}${path}`, {
    ...init,
    headers: { "Content-Type": "application/json", ...init?.headers },
  })
  if (!response.ok) {
    const body = await response.json().catch(() => ({ error: "Request failed" }))
    throw new Error(body.error ?? "Request failed")
  }
  return response.json()
}

export const api = {
  groups: () => request<Group[]>("/api/v1/groups"),
  createGroup: (body: {
    name: string
    currency: string
    ownerName: string
    memberNames: string[]
  }) => request<Group>("/api/v1/groups", { method: "POST", body: JSON.stringify(body) }),
  expenses: (groupId: string) => request<Expense[]>(`/api/v1/groups/${groupId}/expenses`),
  createExpense: (groupId: string, body: {
    description: string
    amountMinor: number
    expenseDate: string
    createdBy?: string
    payers: Payer[]
    participantIds: string[]
  }) => request<Expense>(`/api/v1/groups/${groupId}/expenses`, {
    method: "POST",
    body: JSON.stringify(body),
  }),
  balances: (groupId: string) => request<Record<string, number>>(`/api/v1/groups/${groupId}/balances`),
  reimbursements: (groupId: string) => request<Transfer[]>(`/api/v1/groups/${groupId}/reimbursements`),
  createSettlement: (groupId: string, body: {
    fromMemberId: string
    toMemberId: string
    minorUnits: number
  }) => request<{ status: string }>(`/api/v1/groups/${groupId}/settlements`, {
    method: "POST",
    body: JSON.stringify(body),
  }),
}
