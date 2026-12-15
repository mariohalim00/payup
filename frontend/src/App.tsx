import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ChevronRight, LogOut, Plus, Users } from "lucide-react"
import { api } from "./api"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Skeleton } from "@/components/ui/skeleton"
import { Logo } from "@/components/Logo"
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
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-2xl px-4 py-4 sm:px-6 sm:py-8">
      <header className="flex items-center justify-between gap-3">
        <Link to="/" className="inline-flex min-h-11 items-center"><Logo /></Link>
        <div className="flex items-center gap-1">
          <Link to="/docs" className="inline-flex min-h-11 items-center rounded-md px-3 text-sm font-medium text-muted-foreground hover:text-foreground">API docs</Link>
          <Link to="/account" className="inline-flex min-h-11 items-center rounded-md px-3 text-sm font-medium text-muted-foreground hover:text-foreground">Account</Link>
          <Button
            variant="ghost"
            className="min-h-11"
            aria-label="Sign out"
            onClick={async () => {
              await api.logout()
              await queryClient.clear()
              window.location.assign("/login")
            }}
          >
            <LogOut data-icon="inline-start" /> Sign out
          </Button>
        </div>
      </header>

      <section className="mt-8" aria-labelledby="groups-heading">
        <div className="flex items-end justify-between gap-4">
          <div className="min-w-0">
            <h1 id="groups-heading" className="text-3xl font-semibold tracking-tight">Your groups</h1>
            {account.data && <p className="mt-1 truncate text-sm text-muted-foreground">Signed in as {account.data.email}</p>}
          </div>
      <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button className="min-h-11" />}>
        <Plus data-icon="inline-start" />
        New group
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Create a group</DialogTitle>
          <DialogDescription>Name it, pick a currency, and list the friends who owe (or are owed).</DialogDescription>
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
              <textarea id="members" value={memberNames} onChange={(event) => setMemberNames(event.target.value)} className="min-h-24 w-full rounded-lg border border-input bg-background px-3 py-2 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50" />
            </Field>
            {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          </FieldGroup>
          <DialogFooter>
            <DialogTrigger render={<Button type="button" variant="outline" className="min-h-11" />}>Cancel</DialogTrigger>
            <Button type="submit" className="min-h-11" disabled={createGroup.isPending}>
              {createGroup.isPending ? "Creating..." : "Create group"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
      </Dialog>
        </div>

        <div className="mt-6">
          {groups.isLoading && (
            <div className="flex flex-col gap-3">
              {[1, 2, 3].map((item) => <Skeleton key={item} className="h-16 rounded-2xl" />)}
            </div>
          )}
          {groups.isError && <p role="alert" className="text-destructive">Could not load groups: {groups.error.message}</p>}
          {groups.data?.length === 0 && (
            <div className="flex flex-col items-center gap-4 rounded-2xl border border-border bg-card px-6 py-12 text-center">
              <span className="flex size-12 items-center justify-center rounded-full bg-accent text-accent-foreground"><Users aria-hidden="true" /></span>
              <div>
                <h2 className="text-lg font-semibold">No groups yet, bro</h2>
                <p className="mt-1 text-sm text-muted-foreground">Start one for your trip or flat, add your people, then log the first expense.</p>
              </div>
              <Button className="min-h-11" onClick={() => setOpen(true)}><Plus data-icon="inline-start" />Create your first group</Button>
            </div>
          )}
          {!!groups.data?.length && (
            <ul className="divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card">
              {groups.data.map((group) => (
                <li key={group.id}>
                  <Link to="/groups/$groupId" params={{ groupId: group.id }} className="flex min-h-16 items-center gap-3 px-4 py-3 transition-colors hover:bg-accent focus-visible:bg-accent focus-visible:outline-none">
                    <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-accent text-accent-foreground"><Users aria-hidden="true" /></span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium">{group.name}</span>
                      <span className="block text-sm text-muted-foreground">{group.members.length} members · {group.currency}</span>
                    </span>
                    <ChevronRight aria-hidden="true" className="shrink-0 text-muted-foreground" />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>
    </main>
  )
}

export default App
