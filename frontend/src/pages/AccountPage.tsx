import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Check, KeyRound, LogOut, Trash2 } from "lucide-react"
import { api, type Passkey } from "../api"
import { createPasskey, passkeyErrorMessage, passkeysSupported } from "../passkeys"
import { safeReturnTo } from "./LoginPage"
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Logo } from "@/components/Logo"

function PasswordSection({ hasPassword }: { hasPassword: boolean }) {
  const queryClient = useQueryClient()
  const [current, setCurrent] = useState("")
  const [next, setNext] = useState("")
  const [error, setError] = useState("")
  const [done, setDone] = useState(false)
  const save = useMutation({
    mutationFn: () => api.setPassword({ currentPassword: hasPassword ? current : undefined, newPassword: next }),
    onSuccess: async () => {
      setCurrent("")
      setNext("")
      setError("")
      setDone(true)
      await queryClient.invalidateQueries({ queryKey: ["account"] })
    },
    onError: (mutationError: Error) => {
      setDone(false)
      setError(mutationError.message)
    },
  })

  return (
    <section aria-labelledby="password-heading" className="rounded-2xl border border-border bg-card p-4">
      <h2 id="password-heading" className="text-lg font-semibold">{hasPassword ? "Change password" : "Set a password"}</h2>
      <p className="mt-1 text-sm text-muted-foreground">
        {hasPassword ? "Changing it signs you out everywhere else." : "Sign in with a password instead of waiting for an emailed link."}
      </p>
      <form
        className="mt-4"
        onSubmit={(event) => {
          event.preventDefault()
          setDone(false)
          save.mutate()
        }}
      >
        <FieldGroup>
          {/* Hidden username lets password managers file the credential under the right account. */}
          <input type="text" name="username" autoComplete="username" value="" readOnly hidden />
          {hasPassword && (
            <Field>
              <FieldLabel htmlFor="current-password">Current password</FieldLabel>
              <Input id="current-password" type="password" autoComplete="current-password" value={current} onChange={(event) => setCurrent(event.target.value)} required className="h-11" />
            </Field>
          )}
          <Field>
            <FieldLabel htmlFor="new-password">New password</FieldLabel>
            <Input id="new-password" type="password" autoComplete="new-password" value={next} onChange={(event) => setNext(event.target.value)} required minLength={15} maxLength={128} aria-describedby="new-password-hint" className="h-11" />
            <FieldDescription id="new-password-hint">At least 15 characters. A passphrase of a few random words works well.</FieldDescription>
          </Field>
          {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          {done && <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><Check aria-hidden="true" className="text-owed" /> Password saved.</p>}
          <Button type="submit" className="min-h-11 self-start" disabled={save.isPending}>{save.isPending ? "Saving…" : hasPassword ? "Change password" : "Set password"}</Button>
        </FieldGroup>
      </form>
    </section>
  )
}

function PasskeySection({ hasPassword }: { hasPassword: boolean }) {
  const queryClient = useQueryClient()
  const passkeys = useQuery({ queryKey: ["passkeys"], queryFn: api.passkeys })
  const [error, setError] = useState("")
  const [toRemove, setToRemove] = useState<Passkey | null>(null)
  const add = useMutation({
    mutationFn: async () => {
      const ceremony = await api.beginPasskeyRegistration()
      return api.finishPasskeyRegistration(ceremony.ceremonyId, await createPasskey(ceremony))
    },
    onSuccess: () => {
      setError("")
      return queryClient.invalidateQueries({ queryKey: ["passkeys"] })
    },
    onError: (mutationError: unknown) => setError(passkeyErrorMessage(mutationError)),
  })
  const remove = useMutation({
    mutationFn: (id: string) => api.deletePasskey(id),
    onSuccess: () => {
      setToRemove(null)
      return queryClient.invalidateQueries({ queryKey: ["passkeys"] })
    },
    onError: (mutationError: Error) => {
      setToRemove(null)
      setError(mutationError.message)
    },
  })
  const list = passkeys.data ?? []
  const lastMethod = !hasPassword && list.length === 1

  return (
    <section aria-labelledby="passkeys-heading" className="rounded-2xl border border-border bg-card p-4">
      <h2 id="passkeys-heading" className="text-lg font-semibold">Passkeys</h2>
      <p className="mt-1 text-sm text-muted-foreground">Sign in with your fingerprint, face or device PIN. No password to remember.</p>
      {list.length > 0 && (
        <ul className="mt-4 flex flex-col gap-2">
          {list.map((passkey) => (
            <li key={passkey.id} className="flex items-center justify-between gap-3 rounded-xl border border-border p-3">
              <div className="min-w-0">
                <p className="truncate font-medium">{passkey.name}</p>
                <p className="text-sm text-muted-foreground">{passkey.lastUsedAt ? `Last used ${new Date(passkey.lastUsedAt).toLocaleDateString()}` : "Never used"}</p>
              </div>
              <Button variant="ghost" className="min-h-11" aria-label={`Remove ${passkey.name}`} onClick={() => setToRemove(passkey)}><Trash2 data-icon="inline-start" />Remove</Button>
            </li>
          ))}
        </ul>
      )}
      {error && <p role="alert" className="mt-3 text-sm text-destructive">{error}</p>}
      {passkeysSupported() ? (
        <Button className="mt-4 min-h-11" disabled={add.isPending} onClick={() => { setError(""); add.mutate() }}>
          <KeyRound data-icon="inline-start" />{add.isPending ? "Waiting for passkey…" : "Add a passkey"}
        </Button>
      ) : (
        <p className="mt-4 text-sm text-muted-foreground">This browser does not support passkeys.</p>
      )}
      <AlertDialog open={toRemove !== null} onOpenChange={(open) => { if (!open) setToRemove(null) }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Remove this passkey?</AlertDialogTitle>
            <AlertDialogDescription>
              {lastMethod
                ? "This is your only password or passkey. If you remove it you may be locked out until you can sign in with an emailed link, and that depends on email delivery working."
                : "You will no longer be able to sign in with it."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Keep passkey</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={() => toRemove && remove.mutate(toRemove.id)}>Remove passkey</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  )
}

export default function AccountPage() {
  const queryClient = useQueryClient()
  const account = useQuery({ queryKey: ["account"], queryFn: api.me, retry: false })
  const params = new URLSearchParams(window.location.search)
  const credentialsReset = params.get("credentialsReset") === "1"
  const next = safeReturnTo(params.get("next") ?? "/")

  return (
    <main id="main-content" className="mx-auto min-h-dvh w-full max-w-2xl px-4 py-4 sm:px-6 sm:py-8">
      <header className="flex items-center justify-between gap-3">
        <Link to="/" className="inline-flex min-h-11 items-center"><Logo /></Link>
        <Button
          variant="ghost"
          className="min-h-11"
          onClick={async () => {
            await api.logout()
            queryClient.clear()
            window.location.assign("/login")
          }}
        >
          <LogOut data-icon="inline-start" /> Sign out
        </Button>
      </header>
      <h1 className="mt-8 text-3xl font-semibold tracking-tight">Account</h1>
      {credentialsReset && (
        <div role="status" className="mt-4 rounded-2xl border border-border bg-card p-4 text-sm">
          <p>Email verified. For safety we removed earlier sign-in methods — add a password or passkey again.</p>
          {next !== "/" && <Link to={next} className="mt-2 inline-flex min-h-11 items-center font-medium text-primary underline underline-offset-4">Continue where you left off</Link>}
        </div>
      )}
      {account.data && (
        <div className="mt-6 flex flex-col gap-6">
          <section aria-labelledby="profile-heading" className="rounded-2xl border border-border bg-card p-4">
            <h2 id="profile-heading" className="text-lg font-semibold">{account.data.name}</h2>
            <p className="mt-1 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
              <span className="break-all">{account.data.email}</span>
              <Badge variant={account.data.emailVerified ? "secondary" : "outline"}>{account.data.emailVerified ? "Verified" : "Unverified"}</Badge>
            </p>
            {!account.data.emailVerified && (
              <p className="mt-2 text-sm text-muted-foreground">Use “Email me a sign-in link” on the sign-in page to verify this address. Email-bound invitations need a verified email.</p>
            )}
          </section>
          <PasswordSection key={String(account.data.hasPassword)} hasPassword={account.data.hasPassword} />
          <PasskeySection hasPassword={account.data.hasPassword} />
        </div>
      )}
    </main>
  )
}
