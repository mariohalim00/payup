import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { Copy, Plus, ReceiptText, Scale, ScanLine, Share2, Trash2, Users } from "lucide-react"
import { api, type Expense, type ExpenseInput, type Group, type ItemAllocation, type ReceiptDraft, type SplitMethod } from "../api"
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog"
import { Button, buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { Logo } from "@/components/Logo"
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

  const [tab, setTab] = useState("expenses")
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

  const myBalance = group.currentMemberId ? balances.data?.[group.currentMemberId] : undefined

  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-2xl px-4 py-4 sm:px-6 sm:py-6">
      <div className="flex items-center justify-between gap-2">
        <Link to="/" aria-label="All groups" className="inline-flex min-h-11 items-center rounded-lg">
          <Logo />
        </Link>
        <div className="flex items-center gap-2">
          <GroupSettings group={group} onDeleted={() => { void navigate({ to: "/" }) }} />
          <Button variant="outline" className="min-h-11" onClick={() => { setInviteOpen(true); setInviteUrl(""); setInviteError("") }}>
            <Share2 data-icon="inline-start" /> Invite
          </Button>
        </div>
      </div>

      <header className="mt-8">
        <h1 className="text-2xl font-semibold tracking-tight text-balance">{group.name}</h1>
        <p className="mt-0.5 text-sm text-muted-foreground">{group.currency} · {group.members.map((member) => member.name).join(", ")}</p>
        {balances.isLoading && <Skeleton className="mt-4 h-12 w-48 rounded-xl" />}
        {balances.isError && <p role="alert" className="mt-4 text-sm text-destructive">Could not load balances: {balances.error.message}</p>}
        {myBalance !== undefined && (
          <div className="mt-4">
            <p className="text-sm text-muted-foreground">{myBalance > 0 ? "You're owed" : myBalance < 0 ? "You owe" : "All settled up"}</p>
            <p className={`text-5xl font-semibold tracking-tight tabular-nums ${myBalance > 0 ? "text-owed" : myBalance < 0 ? "text-owes" : "text-muted-foreground"}`}>
              {myBalance > 0 ? "+" : myBalance < 0 ? "−" : ""}{money(Math.abs(myBalance), group.currency)}
            </p>
          </div>
        )}
        <div className="mt-6 grid grid-cols-2 gap-2 sm:flex">
          <Button size="lg" className="col-span-2 min-h-11 sm:col-auto" onClick={() => openNewExpense(group)}>
            <Plus data-icon="inline-start" /> Add expense
          </Button>
          <label className={cn(buttonVariants({ variant: "outline", size: "lg" }), "min-h-11 cursor-pointer has-[:focus-visible]:ring-3 has-[:focus-visible]:ring-ring/50 has-disabled:pointer-events-none has-disabled:opacity-50")}>
            <ScanLine data-icon="inline-start" /> {uploadReceipt.isPending ? "Reading…" : "Scan receipt"}
            <input
              id="receipt-upload"
              name="receipt"
              type="file"
              accept="image/jpeg,image/png"
              className="sr-only"
              onChange={(event) => {
                const file = event.target.files?.[0]
                if (file) uploadReceipt.mutate(file)
                event.target.value = ""
              }}
              disabled={uploadReceipt.isPending}
            />
          </label>
          <Button variant="outline" size="lg" className="min-h-11" onClick={() => setTab("balances")}>
            <Scale data-icon="inline-start" /> Settle up
          </Button>
        </div>
        {uploadReceipt.isPending && <p role="status" className="mt-3 text-sm text-muted-foreground">Reading receipt… this can take a minute or two, please keep this page open. It creates a draft only; review the items and total before recording it.</p>}
        {uploadReceipt.error && <p role="alert" className="mt-3 text-sm text-destructive">{uploadReceipt.error.message}</p>}
      </header>

      <Tabs value={tab} onValueChange={setTab} className="mt-10">
        <TabsList className="grid w-full grid-cols-3 group-data-horizontal/tabs:h-auto">
          <TabsTrigger value="expenses" className="min-h-11"><ReceiptText data-icon="inline-start" />Expenses</TabsTrigger>
          <TabsTrigger value="balances" className="min-h-11"><Scale data-icon="inline-start" />Balances</TabsTrigger>
          <TabsTrigger value="history" className="min-h-11"><Users data-icon="inline-start" />History</TabsTrigger>
        </TabsList>

        <TabsContent value="expenses" className="mt-6 flex flex-col gap-10">
          <section aria-labelledby="expenses-title">
            <h2 id="expenses-title" className="mb-1 text-lg font-semibold tracking-tight">Expenses</h2>
            {expenses.isLoading && <Skeleton className="h-32 rounded-xl" />}
            {expenses.isError && <p role="alert" className="text-destructive">Could not load expenses: {expenses.error.message}</p>}
            {expenses.data?.length === 0 && (
              <div className="flex flex-col items-start gap-3 py-6">
                <p className="font-medium">Nothing to split yet.</p>
                <p className="text-sm text-muted-foreground">Add the first expense and let the IOUs begin, or scan a receipt to get a reviewable draft.</p>
                <Button className="min-h-11" onClick={() => openNewExpense(group)}><Plus data-icon="inline-start" /> Add expense</Button>
              </div>
            )}
            <ul className="divide-y divide-border">
              {expenses.data?.map((expense) => (
                <li key={expense.id} className="flex items-center justify-between gap-3 py-3">
                  <div className="min-w-0">
                    <p className="truncate font-medium">{expense.description}</p>
                    <p className="text-sm text-muted-foreground">
                      Paid by {expense.payers.map((payer) => memberName(group.members, payer.memberId)).join(", ")} · <span className="whitespace-nowrap">{expense.expenseDate}</span> · Split {expense.splitMethod}
                    </p>
                  </div>
                  <div className="flex shrink-0 items-center gap-2">
                    <p className="font-semibold tabular-nums">{money(expense.amountMinor, expense.currency)}</p>
                    {canEdit(expense) && (
                      <Button variant="ghost" className="min-h-11" onClick={() => openEditExpense(expense)}>
                        Edit <span className="sr-only">{expense.description}</span>
                      </Button>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          </section>

          <section aria-labelledby="receipt-drafts-title">
            <div className="mb-1 flex items-center justify-between">
              <h2 id="receipt-drafts-title" className="text-lg font-semibold tracking-tight">Receipt drafts</h2>
              <Badge variant="secondary">{receiptDrafts.data?.filter((draft) => draft.status === "review").length ?? 0} to review</Badge>
            </div>
            {receiptMessage && <p role="alert" className="mb-3 text-sm text-destructive">{receiptMessage}</p>}
            {receiptDrafts.isError && <p role="alert" className="text-sm text-destructive">Could not load receipt drafts: {receiptDrafts.error.message}</p>}
            {receiptDrafts.data?.length === 0 && <p className="py-3 text-sm text-muted-foreground">No receipts waiting. Snap one with Scan receipt and we'll do the typing.</p>}
            <ul className="divide-y divide-border">
              {receiptDrafts.data?.map((draft) => (
                <li key={draft.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                  <div className="min-w-0">
                    <p className="truncate font-medium">{draft.fileName}</p>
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
                </li>
              ))}
            </ul>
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

        <TabsContent value="balances" className="mt-6 flex flex-col gap-10">
          <section aria-labelledby="balances-title">
            <h2 id="balances-title" className="mb-1 text-lg font-semibold tracking-tight">Member balances</h2>
            <ul className="divide-y divide-border">
              {Object.entries(balances.data ?? {}).map(([memberId, balance]) => {
                const name = memberName(group.members, memberId)
                return (
                  <li key={memberId} className="flex min-h-14 items-center gap-3 py-2">
                    <span aria-hidden="true" className="flex size-9 shrink-0 items-center justify-center rounded-full bg-accent text-sm font-medium text-accent-foreground">{name.charAt(0).toUpperCase()}</span>
                    <span className="flex-1 truncate font-medium">{name}</span>
                    <span className="text-right">
                      <span className={`block font-semibold tabular-nums ${balance > 0 ? "text-owed" : balance < 0 ? "text-owes" : "text-muted-foreground"}`}>
                        {balance > 0 ? "+" : balance < 0 ? "−" : ""}{money(Math.abs(balance), group.currency)}
                      </span>
                      <span className="block text-xs text-muted-foreground">{balance > 0 ? "is owed" : balance < 0 ? "owes" : "all settled up"}</span>
                    </span>
                  </li>
                )
              })}
            </ul>
          </section>

          <section aria-labelledby="reimbursements-title">
            <h2 id="reimbursements-title" className="mb-1 text-lg font-semibold tracking-tight">Suggested reimbursements</h2>
            <p className="text-sm text-muted-foreground">Record each payment only after it happens.</p>
            {reimbursements.data?.length === 0 && <p className="py-3 text-sm text-muted-foreground">Everyone is settled. Nobody owes anybody, bro.</p>}
            <ul className="mt-2 divide-y divide-border">
              {reimbursements.data?.map((transfer) => (
                <li key={`${transfer.from}-${transfer.to}`} className="flex items-center justify-between gap-3 py-3">
                  <div className="text-sm">
                    <span className="font-medium">{memberName(group.members, transfer.from)}</span>
                    <span className="text-muted-foreground"> pays </span>
                    <span className="font-medium">{memberName(group.members, transfer.to)}</span>
                    <p className="font-semibold tabular-nums">{money(transfer.minorUnits, group.currency)}</p>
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
                </li>
              ))}
            </ul>
            {recordSettlement.error && <p role="alert" className="mt-2 text-sm text-destructive">{recordSettlement.error.message}</p>}
          </section>
        </TabsContent>

        <TabsContent value="history" className="mt-6">
          <section aria-labelledby="history-title">
            <h2 id="history-title" className="mb-1 text-lg font-semibold tracking-tight">Recorded settlements</h2>
            <p className="text-sm text-muted-foreground">Payments recorded by group members.</p>
            {settlements.isLoading && <Skeleton className="mt-2 h-20 rounded-xl" />}
            {settlements.isError && <p role="alert" className="mt-2 text-sm text-destructive">Could not load settlement history: {settlements.error.message}</p>}
            {settlements.data?.length === 0 && <p className="py-3 text-sm text-muted-foreground">No settlements yet. Nobody has paid up. Yet.</p>}
            <ul className="mt-2 divide-y divide-border">
              {settlements.data?.map((settlement) => (
                <li key={settlement.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
                  <div>
                    <p className="font-medium">{settlement.fromName} paid {settlement.toName}</p>
                    <p className="text-sm text-muted-foreground">{new Date(settlement.createdAt).toLocaleString()}</p>
                  </div>
                  <Badge variant={settlement.cancelled ? "outline" : "secondary"}>
                    {settlement.cancelled ? "Cancelled" : money(settlement.minorUnits, settlement.currency)}
                  </Badge>
                </li>
              ))}
            </ul>
          </section>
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
