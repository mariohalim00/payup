import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { LogOut, Plus, ReceiptText, Users } from "lucide-react"
import { api } from "./api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { Badge } from "@/components/ui/badge"
import { CurrencyPicker } from "@/components/CurrencyPicker"

function App() {
  const queryClient = useQueryClient()
  const groups = useQuery({ queryKey: ["groups"], queryFn: api.groups })
  const account = useQuery({ queryKey: ["account"], queryFn: api.me, retry: false })
  const [open, setOpen] = useState(false)
  const [name, setName] = useState("")
  const [currency, setCurrency] = useState("USD")
  const [memberNames, setMemberNames] = useState("")
  const [error, setError] = useState("")

  const createGroup = useMutation({
    mutationFn: api.createGroup,
    onSuccess: async (group) => {
      await queryClient.invalidateQueries({ queryKey: ["groups"] })
      setOpen(false)
      setName("")
      setMemberNames("")
      window.location.assign(`/groups/${group.id}`)
    },
    onError: (error: Error) => setError(error.message),
  })

  function submit(event: React.FormEvent) {
    event.preventDefault()
    setError("")
    if (!currency) {
      setError("Choose a currency from the list.")
      return
    }
    createGroup.mutate({
      name,
      currency,
      memberNames: memberNames.split("\n").map((value) => value.trim()).filter(Boolean),
    })
  }

  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-6xl px-4 py-6 sm:px-6 sm:py-10">
      <header className="flex items-center justify-between gap-4">
        <div>
          <p className="text-sm font-medium text-muted-foreground">PayUp</p>
          <h1 className="text-3xl font-semibold tracking-tight text-foreground">Shared expenses</h1>
          {account.data && <p className="mt-1 text-sm text-muted-foreground">Signed in as {account.data.email}</p>}
        </div>
        <div className="flex items-center gap-2">
          <Link to="/docs" className="inline-flex min-h-11 items-center rounded-md px-3 text-sm font-medium text-muted-foreground hover:text-foreground">API docs</Link>
          <Button
            variant="outline"
            aria-label="Sign out"
            onClick={async () => {
              await api.logout()
              await queryClient.clear()
              window.location.assign("/login")
            }}
          >
            <LogOut data-icon="inline-start" /> Sign out
          </Button>
          <Dialog open={open} onOpenChange={setOpen}>
          <DialogTrigger render={<Button size="lg" />}>
            <Plus data-icon="inline-start" />
            New group
          </DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Create a group</DialogTitle>
              <DialogDescription>Add the people who share this trip or household.</DialogDescription>
            </DialogHeader>
            <form onSubmit={submit}>
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="group-name">Group name</FieldLabel>
                  <Input id="group-name" value={name} onChange={(event) => setName(event.target.value)} required autoComplete="off" />
                </Field>
                <Field>
                  <FieldLabel htmlFor="currency">Currency</FieldLabel>
                  <CurrencyPicker id="currency" value={currency} onChange={setCurrency} />
                  <FieldDescription>Type to search, then select a currency from the list.</FieldDescription>
                </Field>
                <Field>
                  <FieldLabel htmlFor="members">Friends, one name per line</FieldLabel>
                  <textarea id="members" value={memberNames} onChange={(event) => setMemberNames(event.target.value)} className="min-h-24 w-full rounded-lg border border-input bg-background px-3 py-2 text-base" />
                </Field>
                {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
              </FieldGroup>
              <DialogFooter>
                <DialogTrigger render={<Button type="button" variant="outline" />}>Cancel</DialogTrigger>
                <Button type="submit" disabled={createGroup.isPending}>
                  {createGroup.isPending ? "Creating..." : "Create group"}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
          </Dialog>
        </div>
      </header>

      <section className="mt-8" aria-labelledby="groups-heading">
        <div className="mb-4 flex items-center justify-between">
          <h2 id="groups-heading" className="text-lg font-semibold">Your groups</h2>
          <Badge variant="secondary">{groups.data?.length ?? 0} total</Badge>
        </div>
        {groups.isLoading && (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {[1, 2, 3].map((item) => <Skeleton key={item} className="h-40 rounded-xl" />)}
          </div>
        )}
        {groups.isError && <p role="alert" className="text-destructive">Could not load groups: {groups.error.message}</p>}
        {groups.data?.length === 0 && (
          <Card>
            <CardHeader>
              <CardTitle>Start with a shared trip or household</CardTitle>
              <CardDescription>Create a group, add people, then record the first expense.</CardDescription>
            </CardHeader>
            <CardContent>
              <Button onClick={() => setOpen(true)}><Plus data-icon="inline-start" />Create your first group</Button>
            </CardContent>
          </Card>
        )}
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {groups.data?.map((group) => (
            <Link key={group.id} to="/groups/$groupId" params={{ groupId: group.id }} className="rounded-xl">
              <Card className="h-full transition-colors hover:border-primary/50">
                <CardHeader>
                  <CardTitle>{group.name}</CardTitle>
                  <CardDescription>{group.currency} · {group.members.length} members</CardDescription>
                </CardHeader>
                <CardContent className="flex items-center gap-5 text-sm text-muted-foreground">
                  <span className="flex items-center gap-2"><Users />{group.members.length}</span>
                  <span className="flex items-center gap-2"><ReceiptText />Expenses</span>
                </CardContent>
              </Card>
            </Link>
          ))}
        </div>
      </section>
    </main>
  )
}

export default App
