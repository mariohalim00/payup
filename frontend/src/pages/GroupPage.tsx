import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { ArrowLeft, Copy, Plus, ReceiptText, Scale, Share2, Trash2, Users } from "lucide-react"
import { api, type Expense, type ExpenseInput, type Group, type ItemAllocation, type ReceiptDraft, type SplitMethod } from "../api"
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Badge } from "@/components/ui/badge"
import { Skeleton } from "@/components/ui/skeleton"
import { GroupSettings } from "@/components/GroupSettings"

type ExpenseItemDraft = ItemAllocation & { key: string; amount: string }

function currencyDigits(currency: string) {
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2
}

function currencyScale(currency: string) {
  return 10 ** currencyDigits(currency)
}

function money(amountMinor: number, currency: string) {
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(amountMinor / currencyScale(currency))
}

function amountInput(amountMinor: number, currency: string) {
  const digits = currencyDigits(currency)
  return (amountMinor / 10 ** digits).toFixed(digits)
}

function newItem(memberIds: string[] = []): ExpenseItemDraft {
  return { key: crypto.randomUUID(), description: "", amount: "", minorUnits: 0, memberIds }
}

function isSplitMethod(value: string): value is SplitMethod {
  return value === "equal" || value === "exact" || value === "percentage" || value === "items"
}

const today = new Date().toISOString().slice(0, 10)

export default function GroupPage() {
  const { groupId } = useParams({ from: "/groups/$groupId" })
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const groups = useQuery({ queryKey: ["groups"], queryFn: api.groups })
  const group = groups.data?.find((item) => item.id === groupId)
  const expenses = useQuery({ queryKey: ["expenses", groupId], queryFn: () => api.expenses(groupId), enabled: Boolean(groupId) })
  const balances = useQuery({ queryKey: ["balances", groupId], queryFn: () => api.balances(groupId), enabled: Boolean(groupId) })
  const reimbursements = useQuery({ queryKey: ["reimbursements", groupId], queryFn: () => api.reimbursements(groupId), enabled: Boolean(groupId) })
  const settlements = useQuery({ queryKey: ["settlements", groupId], queryFn: () => api.settlements(groupId), enabled: Boolean(groupId) })
  const receiptDrafts = useQuery({ queryKey: ["receipt-drafts", groupId], queryFn: () => api.receiptDrafts(groupId), enabled: Boolean(groupId) })

  const [expenseOpen, setExpenseOpen] = useState(false)
  const [editing, setEditing] = useState<Expense | null>(null)
  const [description, setDescription] = useState("")
  const [amount, setAmount] = useState("")
  const [expenseDate, setExpenseDate] = useState(today)
  const [payerIds, setPayerIds] = useState<string[]>([])
  const [payerAmounts, setPayerAmounts] = useState<Record<string, string>>({})
  const [participantIds, setParticipantIds] = useState<string[]>([])
  const [splitMethod, setSplitMethod] = useState<SplitMethod>("equal")
  const [exactShares, setExactShares] = useState<Record<string, string>>({})
  const [percentages, setPercentages] = useState<Record<string, string>>({})
  const [items, setItems] = useState<ExpenseItemDraft[]>([])
  const [receiptDraftId, setReceiptDraftId] = useState("")
  const [receiptMessage, setReceiptMessage] = useState("")
  const [draftToDelete, setDraftToDelete] = useState<ReceiptDraft | null>(null)
  const [error, setError] = useState("")
  const [inviteOpen, setInviteOpen] = useState(false)
  const [inviteEmail, setInviteEmail] = useState("")
  const [invitePlaceholderId, setInvitePlaceholderId] = useState("")
  const [inviteUrl, setInviteUrl] = useState("")
  const [inviteError, setInviteError] = useState("")
  const [copied, setCopied] = useState(false)

  const saveExpense = useMutation({
    mutationFn: (variables: { expenseId?: string; body: ExpenseInput; receiptDraftId?: string }) =>
      variables.expenseId
        ? api.updateExpense(groupId, variables.expenseId, variables.body)
        : api.createExpense(groupId, variables.body),
    onSuccess: async (_expense, variables) => {
      setReceiptMessage("")
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["expenses", groupId] }),
        queryClient.invalidateQueries({ queryKey: ["balances", groupId] }),
        queryClient.invalidateQueries({ queryKey: ["reimbursements", groupId] }),
      ])
      if (variables.receiptDraftId) {
        try {
          await api.markReceiptUsed(groupId, variables.receiptDraftId)
          await queryClient.invalidateQueries({ queryKey: ["receipt-drafts", groupId] })
        } catch (markError) {
          const message = markError instanceof Error ? markError.message : "unknown error"
          setReceiptMessage(`Expense saved, but the receipt draft could not be marked as used: ${message}`)
        }
      }
      setExpenseOpen(false)
      setError("")
      setEditing(null)
      setReceiptDraftId("")
    },
    onError: (mutationError: Error) => setError(mutationError.message),
  })

  const recordSettlement = useMutation({
    mutationFn: (body: { fromMemberId: string; toMemberId: string; minorUnits: number }) =>
      api.createSettlement(groupId, body),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["balances", groupId] }),
        queryClient.invalidateQueries({ queryKey: ["reimbursements", groupId] }),
        queryClient.invalidateQueries({ queryKey: ["settlements", groupId] }),
      ])
    },
  })

  const createInvite = useMutation({
    mutationFn: () => api.createInvite(groupId, {
      ...(inviteEmail.trim() ? { email: inviteEmail.trim() } : {}),
      ...(invitePlaceholderId ? { placeholderMemberId: invitePlaceholderId } : {}),
    }),
    onSuccess: ({ inviteUrl: url }) => {
      setInviteUrl(url)
      setInviteError("")
      setCopied(false)
    },
    onError: (mutationError: Error) => setInviteError(mutationError.message),
  })

  const uploadReceipt = useMutation({
    mutationFn: (file: File) => api.uploadReceipt(groupId, file),
    onSuccess: async (draft) => {
      await queryClient.invalidateQueries({ queryKey: ["receipt-drafts", groupId] })
      openReceiptDraft(draft)
    },
  })

  const deleteDraft = useMutation({
    mutationFn: (draftId: string) => api.deleteReceiptDraft(groupId, draftId),
    onSuccess: async () => {
      setDraftToDelete(null)
      await queryClient.invalidateQueries({ queryKey: ["receipt-drafts", groupId] })
    },
  })

  function resetExpense(group: Group) {
    setEditing(null)
    setDescription("")
    setAmount("")
    setExpenseDate(today)
    setPayerIds(group.currentMemberId ? [group.currentMemberId] : [])
    setPayerAmounts({})
    setParticipantIds(group.members.map((member) => member.id))
    setSplitMethod("equal")
    setExactShares({})
    setPercentages({})
    setItems([])
    setReceiptDraftId("")
    setOcrText("")
    setReceiptMessage("")
    setError("")
    setExpenseOpen(true)
  }

  function openNewExpense(group: Group) {
    resetExpense(group)
  }

  function openReceiptDraft(draft: ReceiptDraft) {
    if (!group) return
    openNewExpense(group)
    setReceiptDraftId(draft.id)
    setDescription(draft.suggestedDescription)
    setAmount(draft.suggestedAmountMinor > 0 ? amountInput(draft.suggestedAmountMinor, group.currency) : "")
    setError("")
    setOcrText(draft.ocrText)
    setItems(draft.items.map((item) => ({
      key: crypto.randomUUID(),
      description: item.description,
      amount: amountInput(item.amountMinor, group.currency),
      minorUnits: item.amountMinor,
      memberIds: group.members.map((member) => member.id),
    })))
    if (draft.items.length > 0) setSplitMethod("items")
  }

  const [ocrText, setOcrText] = useState("")

  function openEditExpense(expense: Expense) {
    if (!group) return
    setEditing(expense)
    setReceiptDraftId("")
    setDescription(expense.description)
    setAmount(amountInput(expense.amountMinor, expense.currency))
    setExpenseDate(expense.expenseDate)
    setPayerIds(expense.payers.map((payer) => payer.memberId))
    setPayerAmounts(Object.fromEntries(expense.payers.map((payer) => [payer.memberId, amountInput(payer.minorUnits, expense.currency)])))
    const participants = expense.splitData.participantIds?.length
      ? expense.splitData.participantIds
      : expense.shares.map((share) => share.memberId)
    setParticipantIds(participants)
    setSplitMethod(expense.splitMethod)
    setExactShares(Object.fromEntries(participants.map((memberId, index) => [
      memberId,
      amountInput(expense.splitData.exactShares?.[index] ?? expense.shares.find((share) => share.memberId === memberId)?.minorUnits ?? 0, expense.currency),
    ])))
    setPercentages(Object.fromEntries(participants.map((memberId, index) => [
      memberId,
      ((expense.splitData.percentages?.[index] ?? Math.round((expense.shares.find((share) => share.memberId === memberId)?.minorUnits ?? 0) * 10000 / expense.amountMinor)) / 100).toString(),
    ])))
    setItems((expense.splitData.items ?? []).map((item) => ({
      ...item,
      key: crypto.randomUUID(),
      amount: amountInput(item.minorUnits, expense.currency),
    })))
    setError("")
    setOcrText("")
    setExpenseOpen(true)
  }

  function submitExpense(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!group) return
    const scale = currencyScale(group.currency)
    const amountMinor = Math.round(Number(amount) * scale)
    if (!Number.isSafeInteger(amountMinor) || amountMinor <= 0) {
      setError("Enter a valid positive amount.")
      return
    }
    if (!payerIds.length || !participantIds.length) {
      setError("Choose at least one payer and one participant.")
      return
    }
    const payers = payerIds.map((memberId) => ({
      memberId,
      minorUnits: payerIds.length === 1
        ? amountMinor
        : Math.round(Number(payerAmounts[memberId] ?? "0") * scale),
    }))
    const body: ExpenseInput = {
      description,
      amountMinor,
      expenseDate,
      payers,
      participantIds,
      splitMethod,
    }
    if (splitMethod === "exact") {
      body.exactShares = participantIds.map((id) => Math.round(Number(exactShares[id] ?? "0") * scale))
    } else if (splitMethod === "percentage") {
      body.percentages = participantIds.map((id) => Math.round(Number(percentages[id] ?? "0") * 100))
    } else if (splitMethod === "items") {
      body.items = items.map((item) => ({
        description: item.description,
        minorUnits: Math.round(Number(item.amount) * scale),
        memberIds: item.memberIds,
      }))
    }
    setError("")
    saveExpense.mutate({
      expenseId: editing?.id,
      body: editing ? { ...body, version: editing.version } : body,
      receiptDraftId: receiptDraftId || undefined,
    })
  }

  function toggleParticipant(memberId: string) {
    setParticipantIds((selected) => selected.includes(memberId)
      ? selected.filter((id) => id !== memberId)
      : [...selected, memberId])
  }

  function togglePayer(memberId: string) {
    setPayerIds((selected) => selected.includes(memberId)
      ? selected.filter((id) => id !== memberId)
      : [...selected, memberId])
  }

  const memberName = (members: Group["members"], id: string) =>
    members.find((member) => member.id === id)?.name ?? "Member"
  const canEdit = (expense: Expense) =>
    group && (expense.createdBy === group.currentMemberId || group.ownerId === group.currentMemberId)

  if (groups.isLoading) {
    return <main className="mx-auto max-w-6xl px-4 py-8"><Skeleton className="h-24 rounded-xl" /></main>
  }
  if (groups.isError) {
    return <main id="main-content" className="mx-auto max-w-6xl px-4 py-8"><p role="alert" className="text-destructive">Could not load this group: {groups.error.message}</p></main>
  }
  if (!group) {
    return <main id="main-content" className="mx-auto max-w-6xl px-4 py-8"><p>This group is not available in your account.</p><Link to="/" className="underline">Return to groups</Link></main>
  }

  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-10">
      <Link to="/" className="inline-flex min-h-11 items-center gap-2 text-sm font-medium text-muted-foreground hover:text-foreground">
        <ArrowLeft aria-hidden="true" /> All groups
      </Link>

      <header className="mt-4 flex flex-wrap items-end justify-between gap-4">
        <div>
          <Badge variant="secondary">{group.currency}</Badge>
          <h1 className="mt-2 text-3xl font-semibold tracking-tight">{group.name}</h1>
          <p className="mt-1 text-sm text-muted-foreground">{group.members.map((member) => member.name).join(", ")}</p>
        </div>
        <div className="flex flex-wrap gap-2">
          <GroupSettings group={group} onDeleted={() => { void navigate({ to: "/" }) }} />
          <Button variant="outline" className="min-h-11" onClick={() => { setInviteOpen(true); setInviteUrl(""); setInviteError("") }}>
            <Share2 data-icon="inline-start" /> Invite
          </Button>
          <Button size="lg" className="min-h-11" onClick={() => openNewExpense(group)}>
            <Plus data-icon="inline-start" /> Expense
          </Button>
        </div>
      </header>

      <Tabs defaultValue="expenses" className="mt-8">
        <TabsList className="grid w-full grid-cols-3">
          <TabsTrigger value="expenses"><ReceiptText data-icon="inline-start" />Expenses</TabsTrigger>
          <TabsTrigger value="balances"><Scale data-icon="inline-start" />Balances</TabsTrigger>
          <TabsTrigger value="history"><Users data-icon="inline-start" />History</TabsTrigger>
        </TabsList>

        <TabsContent value="expenses" className="mt-5 flex flex-col gap-5">
          <Card>
            <CardHeader>
              <CardTitle>Scan a receipt</CardTitle>
              <CardDescription>Reading a receipt can take up to a minute or two. It creates a draft only; review the items and total before recording it.</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-2 sm:flex-row sm:items-end">
              <Field className="max-w-md">
                <FieldLabel htmlFor="receipt-upload">Receipt image (JPEG or PNG)</FieldLabel>
                <Input
                  id="receipt-upload"
                  name="receipt"
                  type="file"
                  accept="image/jpeg,image/png"
                  onChange={(event) => {
                    const file = event.target.files?.[0]
                    if (file) uploadReceipt.mutate(file)
                    event.target.value = ""
                  }}
                  disabled={uploadReceipt.isPending}
                />
              </Field>
              {uploadReceipt.isPending && <p role="status" className="text-sm text-muted-foreground">Reading receipt… this can take a minute, please keep this page open.</p>}
              {uploadReceipt.error && <p role="alert" className="text-sm text-destructive">{uploadReceipt.error.message}</p>}
            </CardContent>
          </Card>

          {expenses.isLoading && <Skeleton className="h-32 rounded-xl" />}
          {expenses.isError && <p role="alert" className="text-destructive">Could not load expenses: {expenses.error.message}</p>}
          {expenses.data?.length === 0 && (
            <Card>
              <CardHeader>
                <CardTitle>No expenses yet</CardTitle>
                <CardDescription>Add a payment to start the shared balance, or scan a receipt to create a reviewable draft.</CardDescription>
              </CardHeader>
            </Card>
          )}
          <div className="flex flex-col gap-3">
            {expenses.data?.map((expense) => (
              <Card key={expense.id}>
                <CardContent className="flex flex-wrap items-center justify-between gap-4 pt-6">
                  <div>
                    <p className="font-semibold">{expense.description}</p>
                    <p className="text-sm text-muted-foreground">{expense.expenseDate} · Split {expense.splitMethod}</p>
                    <p className="text-sm text-muted-foreground">
                      Paid by {expense.payers.map((payer) => memberName(group.members, payer.memberId)).join(", ")}
                    </p>
                  </div>
                  <div className="flex items-center gap-3">
                    <p className="tabular-nums font-semibold">{money(expense.amountMinor, expense.currency)}</p>
                    {canEdit(expense) && (
                      <Button variant="outline" className="min-h-11" onClick={() => openEditExpense(expense)}>
                        Edit <span className="sr-only">{expense.description}</span>
                      </Button>
                    )}
                  </div>
                </CardContent>
              </Card>
            ))}
          </div>

          <section aria-labelledby="receipt-drafts-title">
            <div className="mb-3 flex items-center justify-between">
              <h2 id="receipt-drafts-title" className="text-lg font-semibold">Receipt drafts</h2>
              <Badge variant="secondary">{receiptDrafts.data?.filter((draft) => draft.status === "review").length ?? 0} to review</Badge>
            </div>
            {receiptMessage && <p role="alert" className="mb-3 text-sm text-destructive">{receiptMessage}</p>}
            {receiptDrafts.isError && <p role="alert" className="text-sm text-destructive">Could not load receipt drafts: {receiptDrafts.error.message}</p>}
            {receiptDrafts.data?.map((draft) => (
              <Card key={draft.id} className="mb-3">
                <CardContent className="flex flex-wrap items-center justify-between gap-3 pt-6">
                  <div>
                    <p className="font-medium">{draft.fileName}</p>
                    <p className="text-sm text-muted-foreground">
                      {draft.suggestedDescription || "Description needs review"}
                      {draft.suggestedAmountMinor > 0 && ` · Suggested ${money(draft.suggestedAmountMinor, group.currency)}`}
                    </p>
                  </div>
                  {draft.engine === "tesseract" && draft.status === "review" && (
                    <p className="w-full text-sm text-muted-foreground">Basic scan used. Check the items and amounts carefully.</p>
                  )}
                  <div className="flex items-center gap-2">
                    {draft.status === "review" ? (
                      <Button variant="outline" className="min-h-11" onClick={() => openReceiptDraft(draft)}>Review draft</Button>
                    ) : <Badge variant="outline">Used</Badge>}
                    <Button
                      variant="ghost"
                      size="icon"
                      className="min-h-11 min-w-11"
                      aria-label={`Delete receipt draft ${draft.fileName}`}
                      onClick={() => {
                        deleteDraft.reset()
                        setDraftToDelete(draft)
                      }}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </CardContent>
              </Card>
            ))}
          </section>

          <AlertDialog open={draftToDelete !== null} onOpenChange={(open) => { if (!open) setDraftToDelete(null) }}>
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>Delete this receipt draft?</AlertDialogTitle>
                <AlertDialogDescription>
                  {draftToDelete?.fileName} and its suggested items will be removed for everyone in the group. Expenses already recorded from it are not affected.
                </AlertDialogDescription>
              </AlertDialogHeader>
              {deleteDraft.error && <p role="alert" className="text-sm text-destructive">{deleteDraft.error.message}</p>}
              <AlertDialogFooter>
                <AlertDialogCancel disabled={deleteDraft.isPending}>Cancel</AlertDialogCancel>
                <AlertDialogAction
                  variant="destructive"
                  disabled={deleteDraft.isPending}
                  onClick={() => draftToDelete && deleteDraft.mutate(draftToDelete.id)}
                >
                  {deleteDraft.isPending ? "Deleting…" : "Delete draft"}
                </AlertDialogAction>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        </TabsContent>

        <TabsContent value="balances" className="mt-5">
          <div className="grid gap-4 md:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle>Member balances</CardTitle>
                <CardDescription>Positive balances are owed to that member.</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {Object.entries(balances.data ?? {}).map(([memberId, balance]) => (
                  <div key={memberId} className="flex items-center justify-between border-b border-border pb-3 last:border-0">
                    <span>{memberName(group.members, memberId)}</span>
                    <span className="tabular-nums font-semibold">{money(balance, group.currency)}</span>
                  </div>
                ))}
              </CardContent>
            </Card>
            <Card>
              <CardHeader>
                <CardTitle>Suggested reimbursements</CardTitle>
                <CardDescription>Record each payment only after it happens.</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {reimbursements.data?.length === 0 && <p className="text-sm text-muted-foreground">Everyone is settled.</p>}
                {reimbursements.data?.map((transfer) => (
                  <div key={`${transfer.from}-${transfer.to}`} className="flex items-center justify-between gap-3 border-b border-border pb-3 last:border-0">
                    <div className="text-sm">
                      <span className="font-medium">{memberName(group.members, transfer.from)}</span>
                      <span className="text-muted-foreground"> pays </span>
                      <span className="font-medium">{memberName(group.members, transfer.to)}</span>
                      <p className="tabular-nums font-semibold">{money(transfer.minorUnits, group.currency)}</p>
                    </div>
                    <Button
                      className="min-h-11"
                      variant="outline"
                      disabled={recordSettlement.isPending}
                      onClick={() => recordSettlement.mutate({
                        fromMemberId: transfer.from,
                        toMemberId: transfer.to,
                        minorUnits: transfer.minorUnits,
                      })}
                    >Record</Button>
                  </div>
                ))}
                {recordSettlement.error && <p role="alert" className="text-sm text-destructive">{recordSettlement.error.message}</p>}
              </CardContent>
            </Card>
          </div>
        </TabsContent>

        <TabsContent value="history" className="mt-5">
          <Card>
            <CardHeader>
              <CardTitle>Recorded settlements</CardTitle>
              <CardDescription>Payments recorded by group members.</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              {settlements.isLoading && <Skeleton className="h-20 rounded-lg" />}
              {settlements.isError && <p role="alert" className="text-sm text-destructive">Could not load settlement history: {settlements.error.message}</p>}
              {settlements.data?.length === 0 && <p className="text-sm text-muted-foreground">No settlement payments recorded yet.</p>}
              {settlements.data?.map((settlement) => (
                <div key={settlement.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-border pb-3 last:border-0">
                  <div>
                    <p className="font-medium">{settlement.fromName} paid {settlement.toName}</p>
                    <p className="text-sm text-muted-foreground">{new Date(settlement.createdAt).toLocaleString()}</p>
                  </div>
                  <Badge variant={settlement.cancelled ? "outline" : "secondary"}>
                    {settlement.cancelled ? "Cancelled" : money(settlement.minorUnits, settlement.currency)}
                  </Badge>
                </div>
              ))}
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>

      <Dialog open={expenseOpen} onOpenChange={setExpenseOpen}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{editing ? "Edit expense" : receiptDraftId ? "Review receipt draft" : "Add an expense"}</DialogTitle>
            <DialogDescription>Review the payer, participants, and split before saving. Shares must add up to the total.</DialogDescription>
          </DialogHeader>
          <form onSubmit={submitExpense}>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="expense-description">Description</FieldLabel>
                <Input id="expense-description" name="description" value={description} onChange={(event) => setDescription(event.target.value)} required />
              </Field>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field>
                  <FieldLabel htmlFor="expense-amount">Total ({group.currency})</FieldLabel>
                  <Input id="expense-amount" name="amount" type="number" inputMode="decimal" min="0.01" step="0.01" value={amount} onChange={(event) => setAmount(event.target.value)} required />
                </Field>
                <Field>
                  <FieldLabel htmlFor="expense-date">Date</FieldLabel>
                  <Input id="expense-date" name="expenseDate" type="date" value={expenseDate} onChange={(event) => setExpenseDate(event.target.value)} required />
                </Field>
              </div>

              <FieldSet>
                <FieldLegend variant="label">Paid by</FieldLegend>
                {group.members.map((member) => (
                  <label key={member.id} className="flex min-h-11 items-center gap-3 text-sm">
                    <input type="checkbox" checked={payerIds.includes(member.id)} onChange={() => togglePayer(member.id)} />
                    <span className="flex-1">{member.name}</span>
                    {payerIds.includes(member.id) && payerIds.length > 1 && (
                      <Input
                        aria-label={`Amount paid by ${member.name}`}
                        className="max-w-32"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        step="0.01"
                        value={payerAmounts[member.id] ?? ""}
                        onChange={(event) => setPayerAmounts((current) => ({ ...current, [member.id]: event.target.value }))}
                        required
                      />
                    )}
                  </label>
                ))}
                <FieldDescription>For one payer, the full total is assigned automatically. Multiple contributions must sum to the total.</FieldDescription>
              </FieldSet>

              <FieldSet>
                <FieldLegend variant="label">Split among</FieldLegend>
                {group.members.map((member) => (
                  <label key={member.id} className="flex min-h-11 items-center gap-3 text-sm">
                    <input type="checkbox" checked={participantIds.includes(member.id)} onChange={() => toggleParticipant(member.id)} />
                    <span className="flex-1">{member.name}</span>
                    {participantIds.includes(member.id) && splitMethod === "exact" && (
                      <Input
                        aria-label={`Exact share for ${member.name}`}
                        className="max-w-32"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        step="0.01"
                        value={exactShares[member.id] ?? ""}
                        onChange={(event) => setExactShares((current) => ({ ...current, [member.id]: event.target.value }))}
                        required
                      />
                    )}
                    {participantIds.includes(member.id) && splitMethod === "percentage" && (
                      <Input
                        aria-label={`Percentage share for ${member.name}`}
                        className="max-w-32"
                        type="number"
                        inputMode="decimal"
                        min="0"
                        max="100"
                        step="0.01"
                        value={percentages[member.id] ?? ""}
                        onChange={(event) => setPercentages((current) => ({ ...current, [member.id]: event.target.value }))}
                        required
                      />
                    )}
                  </label>
                ))}
              </FieldSet>

              <Field>
                <FieldLabel htmlFor="split-method">Split method</FieldLabel>
                <select
                  id="split-method"
                  name="splitMethod"
                  value={splitMethod}
                  onChange={(event) => {
                    if (isSplitMethod(event.target.value)) setSplitMethod(event.target.value)
                  }}
                  className="min-h-11 w-full rounded-lg border border-input bg-background px-3"
                >
                  <option value="equal">Equally</option>
                  <option value="exact">Exact amounts</option>
                  <option value="percentage">Percentages</option>
                  <option value="items">By item</option>
                </select>
                {splitMethod === "percentage" && <FieldDescription>Enter percentages that total 100%.</FieldDescription>}
                {splitMethod === "exact" && <FieldDescription>Enter exact amounts that add up to the expense total.</FieldDescription>}
              </Field>

              {splitMethod === "items" && (
                <FieldSet>
                  <FieldLegend variant="label">Itemized split</FieldLegend>
                  {items.map((item, index) => (
                    <div key={item.key} className="flex flex-col gap-3 rounded-lg border border-border p-3">
                      <div className="grid gap-3 sm:grid-cols-[1fr_10rem]">
                        <Field>
                          <FieldLabel htmlFor={`item-description-${item.key}`}>Item description</FieldLabel>
                          <Input
                            id={`item-description-${item.key}`}
                            value={item.description}
                            onChange={(event) => setItems((current) => current.map((entry, itemIndex) =>
                              itemIndex === index ? { ...entry, description: event.target.value } : entry,
                            ))}
                            required
                          />
                        </Field>
                        <Field>
                          <FieldLabel htmlFor={`item-amount-${item.key}`}>Item amount</FieldLabel>
                          <Input
                            id={`item-amount-${item.key}`}
                            type="number"
                            inputMode="decimal"
                            min="0"
                            step="0.01"
                            value={item.amount}
                            onChange={(event) => setItems((current) => current.map((entry, itemIndex) =>
                              itemIndex === index ? { ...entry, amount: event.target.value } : entry,
                            ))}
                            required
                          />
                        </Field>
                      </div>
                      <FieldDescription>Shared by</FieldDescription>
                      <div className="flex flex-wrap gap-x-4 gap-y-2">
                        {participantIds.map((memberId) => (
                          <label key={memberId} className="flex min-h-11 items-center gap-2 text-sm">
                            <input
                              type="checkbox"
                              checked={item.memberIds.includes(memberId)}
                              onChange={() => setItems((current) => current.map((entry, itemIndex) => {
                                if (itemIndex !== index) return entry
                                const memberIds = entry.memberIds.includes(memberId)
                                  ? entry.memberIds.filter((id) => id !== memberId)
                                  : [...entry.memberIds, memberId]
                                return { ...entry, memberIds }
                              }))}
                            />
                            {memberName(group.members, memberId)}
                          </label>
                        ))}
                      </div>
                      <Button type="button" variant="outline" className="min-h-11 self-start" onClick={() => setItems((current) => current.filter((entry) => entry.key !== item.key))}>
                        Remove item
                      </Button>
                    </div>
                  ))}
                  <Button type="button" variant="outline" className="min-h-11 self-start" onClick={() => setItems((current) => [...current, newItem(participantIds)])}>
                    <Plus data-icon="inline-start" /> Add item
                  </Button>
                  <FieldDescription>Each item is divided equally between its selected participants; item amounts must total the expense.</FieldDescription>
                </FieldSet>
              )}

              {ocrText && (
                <details className="rounded-lg border border-border p-3">
                  <summary className="min-h-11 cursor-pointer content-center font-medium">OCR text from receipt</summary>
                  <pre className="mt-2 max-h-48 overflow-auto whitespace-pre-wrap text-sm text-muted-foreground">{ocrText}</pre>
                </details>
              )}
              {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            </FieldGroup>
            <DialogFooter className="mt-5">
              <Button type="button" variant="outline" className="min-h-11" onClick={() => setExpenseOpen(false)}>Cancel</Button>
              <Button type="submit" className="min-h-11" disabled={saveExpense.isPending}>
                {saveExpense.isPending ? "Saving…" : editing ? "Save changes" : "Save expense"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={inviteOpen} onOpenChange={setInviteOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Invite someone</DialogTitle>
            <DialogDescription>Create a private link that expires in seven days. You can restrict it to an email and link it to a placeholder member.</DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="invite-email">Email (optional)</FieldLabel>
              <Input id="invite-email" name="email" type="email" autoComplete="email" value={inviteEmail} onChange={(event) => setInviteEmail(event.target.value)} />
            </Field>
            <Field>
              <FieldLabel htmlFor="invite-member">Link to a placeholder member (optional)</FieldLabel>
              <select id="invite-member" value={invitePlaceholderId} onChange={(event) => setInvitePlaceholderId(event.target.value)} className="min-h-11 w-full rounded-lg border border-input bg-background px-3">
                <option value="">Create a new group member</option>
                {group.members.filter((member) => member.placeholder).map((member) => (
                  <option key={member.id} value={member.id}>{member.name}</option>
                ))}
              </select>
            </Field>
            {inviteUrl && (
              <Field>
                <FieldLabel htmlFor="invite-url">Invitation link</FieldLabel>
                <Input id="invite-url" readOnly value={inviteUrl} onFocus={(event) => event.currentTarget.select()} />
                <Button
                  type="button"
                  variant="outline"
                  className="min-h-11 self-start"
                  onClick={async () => {
                    try {
                      await navigator.clipboard.writeText(inviteUrl)
                      setCopied(true)
                    } catch {
                      setInviteError("Copy is unavailable in this browser. Select the invitation link to copy it.")
                    }
                  }}
                >
                  <Copy data-icon="inline-start" /> {copied ? "Copied" : "Copy link"}
                </Button>
              </Field>
            )}
            {inviteError && <p role="alert" className="text-sm text-destructive">{inviteError}</p>}
          </FieldGroup>
          <DialogFooter>
            <Button type="button" variant="outline" className="min-h-11" onClick={() => setInviteOpen(false)}>Close</Button>
            {!inviteUrl && <Button className="min-h-11" disabled={createInvite.isPending} onClick={() => createInvite.mutate()}>
              {createInvite.isPending ? "Creating link…" : "Create invitation"}
            </Button>}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </main>
  )
}
