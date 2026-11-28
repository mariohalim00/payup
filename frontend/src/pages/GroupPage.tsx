import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useParams } from "@tanstack/react-router"
import { ArrowLeft, Plus, ReceiptText, Scale } from "lucide-react"
import { api, type Group } from "../api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { Badge } from "@/components/ui/badge"
import { Skeleton } from "@/components/ui/skeleton"

function money(amountMinor: number, currency: string) {
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).format(amountMinor / 100)
}

const today = new Date().toISOString().slice(0, 10)

export default function GroupPage() {
  const { groupId } = useParams({ from: "/groups/$groupId" })
  const queryClient = useQueryClient()
  const groups = useQuery({ queryKey: ["groups"], queryFn: api.groups })
  const group = groups.data?.find((item) => item.id === groupId)
  const expenses = useQuery({ queryKey: ["expenses", groupId], queryFn: () => api.expenses(groupId), enabled: Boolean(groupId) })
  const balances = useQuery({ queryKey: ["balances", groupId], queryFn: () => api.balances(groupId), enabled: Boolean(groupId) })
  const reimbursements = useQuery({ queryKey: ["reimbursements", groupId], queryFn: () => api.reimbursements(groupId), enabled: Boolean(groupId) })

  const [expenseOpen, setExpenseOpen] = useState(false)
  const [description, setDescription] = useState("")
  const [amount, setAmount] = useState("")
  const [expenseDate, setExpenseDate] = useState(today)
  const [payerId, setPayerId] = useState("")
  const [error, setError] = useState("")

  const createExpense = useMutation({
    mutationFn: (body: Parameters<typeof api.createExpense>[1]) => api.createExpense(groupId, body),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["expenses", groupId] }),
        queryClient.invalidateQueries({ queryKey: ["balances", groupId] }),
        queryClient.invalidateQueries({ queryKey: ["reimbursements", groupId] }),
      ])
      setExpenseOpen(false)
      setDescription("")
      setAmount("")
      setError("")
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
      ])
    },
  })

  function submitExpense(event: React.FormEvent) {
    event.preventDefault()
    if (!group) return
    const parsed = Math.round(Number(amount) * 100)
    if (!Number.isFinite(parsed) || parsed <= 0) {
      setError("Enter a valid positive amount.")
      return
    }
    const selectedPayer = payerId || group.members[0]?.id
    if (!selectedPayer) {
      setError("Add at least one member.")
      return
    }
    setError("")
    createExpense.mutate({
      description,
      amountMinor: parsed,
      expenseDate,
      createdBy: group.ownerId,
      payers: [{ memberId: selectedPayer, minorUnits: parsed }],
      participantIds: group.members.map((member) => member.id),
    })
  }

  const memberName = (members: Group["members"], id: string) =>
    members.find((member) => member.id === id)?.name ?? "Member"

  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-10">
      <Link to="/" className="inline-flex min-h-11 items-center gap-2 text-sm font-medium text-muted-foreground hover:text-foreground">
        <ArrowLeft />
        All groups
      </Link>

      {groups.isLoading && <Skeleton className="mt-6 h-24 rounded-xl" />}
      {group && (
        <>
          <header className="mt-4 flex items-end justify-between gap-4">
            <div>
              <Badge variant="secondary">{group.currency}</Badge>
              <h1 className="mt-2 text-3xl font-semibold tracking-tight">{group.name}</h1>
              <p className="mt-1 text-sm text-muted-foreground">{group.members.map((member) => member.name).join(", ")}</p>
            </div>
            <Dialog open={expenseOpen} onOpenChange={setExpenseOpen}>
              <DialogTrigger render={<Button size="lg" />}>
                <Plus data-icon="inline-start" />
                Expense
              </DialogTrigger>
              <DialogContent>
                <DialogHeader>
                  <DialogTitle>Add an expense</DialogTitle>
                  <DialogDescription>The amount is split equally between every group member.</DialogDescription>
                </DialogHeader>
                <form onSubmit={submitExpense}>
                  <FieldGroup>
                    <Field>
                      <FieldLabel htmlFor="expense-description">Description</FieldLabel>
                      <Input id="expense-description" value={description} onChange={(event) => setDescription(event.target.value)} required />
                    </Field>
                    <Field>
                      <FieldLabel htmlFor="expense-amount">Amount</FieldLabel>
                      <Input id="expense-amount" type="number" inputMode="decimal" min="0.01" step="0.01" value={amount} onChange={(event) => setAmount(event.target.value)} required />
                    </Field>
                    <Field>
                      <FieldLabel htmlFor="expense-date">Date</FieldLabel>
                      <Input id="expense-date" type="date" value={expenseDate} onChange={(event) => setExpenseDate(event.target.value)} required />
                    </Field>
                    <Field>
                      <FieldLabel htmlFor="expense-payer">Paid by</FieldLabel>
                      <select id="expense-payer" value={payerId} onChange={(event) => setPayerId(event.target.value)} className="min-h-12 w-full rounded-lg border border-input bg-background px-3">
                        {group.members.map((member) => (
                          <option key={member.id} value={member.id}>{member.name}</option>
                        ))}
                      </select>
                    </Field>
                    {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
                  </FieldGroup>
                  <DialogFooter>
                    <DialogTrigger render={<Button type="button" variant="outline" />}>Cancel</DialogTrigger>
                    <Button type="submit" disabled={createExpense.isPending}>
                      {createExpense.isPending ? "Saving..." : "Save expense"}
                    </Button>
                  </DialogFooter>
                </form>
              </DialogContent>
            </Dialog>
          </header>

          <Tabs defaultValue="expenses" className="mt-8">
            <TabsList className="grid w-full grid-cols-2">
              <TabsTrigger value="expenses"><ReceiptText />Expenses</TabsTrigger>
              <TabsTrigger value="balances"><Scale />Balances</TabsTrigger>
            </TabsList>
            <TabsContent value="expenses" className="mt-5">
              {expenses.isLoading && <Skeleton className="h-32 rounded-xl" />}
              {expenses.data?.length === 0 && (
                <Card>
                  <CardHeader>
                    <CardTitle>No expenses yet</CardTitle>
                    <CardDescription>Add the first payment to start the shared balance.</CardDescription>
                  </CardHeader>
                </Card>
              )}
              <div className="flex flex-col gap-3">
                {expenses.data?.map((expense) => (
                  <Card key={expense.id}>
                    <CardContent className="flex items-center justify-between gap-4 pt-6">
                      <div>
                        <p className="font-semibold">{expense.description}</p>
                        <p className="text-sm text-muted-foreground">{expense.expenseDate}</p>
                      </div>
                      <p className="tabular-nums font-semibold">{money(expense.amountMinor, expense.currency)}</p>
                    </CardContent>
                  </Card>
                ))}
              </div>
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
                        <span className={balance >= 0 ? "font-semibold text-primary" : "font-semibold"}>{money(balance, group.currency)}</span>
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
                      <div key={`${transfer.From}-${transfer.To}`} className="flex items-center justify-between gap-3 border-b border-border pb-3 last:border-0">
                        <div className="text-sm">
                          <span className="font-medium">{memberName(group.members, transfer.From)}</span>
                          <span className="text-muted-foreground"> pays </span>
                          <span className="font-medium">{memberName(group.members, transfer.To)}</span>
                          <p className="tabular-nums font-semibold">{money(transfer.MinorUnits, group.currency)}</p>
                        </div>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={recordSettlement.isPending}
                          onClick={() => recordSettlement.mutate({
                            fromMemberId: transfer.From,
                            toMemberId: transfer.To,
                            minorUnits: transfer.MinorUnits,
                          })}
                        >
                          Record
                        </Button>
                      </div>
                    ))}
                  </CardContent>
                </Card>
              </div>
            </TabsContent>
          </Tabs>
        </>
      )}
    </main>
  )
}
