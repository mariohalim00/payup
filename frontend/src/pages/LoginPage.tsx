import { useEffect, useRef, useState } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowRight, Check, KeyRound } from "lucide-react"
import { api } from "../api"
import { createPasskey, getPasskey, passkeyErrorMessage, passkeysSupported } from "../passkeys"
import { Button } from "@/components/ui/button"
import { Logo } from "@/components/Logo"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

export function safeReturnTo(value: string) {
  return value.startsWith("/") && !value.startsWith("//") && !value.includes("\\") ? value : "/"
}

export default function LoginPage({ returnTo = "/" }: { returnTo?: string }) {
  const queryClient = useQueryClient()
  const [mode, setMode] = useState<"signin" | "signup">("signin")
  const [name, setName] = useState("")
  const [email, setEmail] = useState("")
  const [password, setPassword] = useState("")
  const [usePassword, setUsePassword] = useState(false)
  const [developmentLink, setDevelopmentLink] = useState("")
  const [linkSent, setLinkSent] = useState(false)
  const [error, setError] = useState("")
  const token = new URLSearchParams(window.location.search).get("token")
  const next = safeReturnTo(new URLSearchParams(window.location.search).get("next") ?? returnTo)
  const verificationStarted = useRef(false)

  const requestLink = useMutation({
    mutationFn: () => api.requestMagicLink(email, next),
    onSuccess: (response) => {
      setDevelopmentLink(response.developmentLink ?? "")
      setLinkSent(true)
      setError("")
    },
    onError: (mutationError: Error) => setError(mutationError.message),
  })

  const passwordAuth = useMutation({
    mutationFn: () => (mode === "signup" ? api.signup({ name, email, password }) : api.login({ email, password })),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["account"] })
      window.location.assign(next)
    },
    onError: (mutationError: Error) => setError(mutationError.message),
  })

  const passkeyAuth = useMutation({
    mutationFn: async () => {
      if (mode === "signup") {
        const ceremony = await api.beginPasskeySignup({ name, email })
        return api.finishPasskeySignup(ceremony.ceremonyId, await createPasskey(ceremony))
      }
      const ceremony = await api.beginPasskeyLogin()
      return api.finishPasskeyLogin(ceremony.ceremonyId, await getPasskey(ceremony))
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["account"] })
      window.location.assign(next)
    },
    onError: (mutationError: unknown) => setError(passkeyErrorMessage(mutationError)),
  })

  useEffect(() => {
    if (!token || verificationStarted.current) return
    verificationStarted.current = true
    api.verifyMagicLink(token)
      .then(async (result) => {
        await queryClient.invalidateQueries({ queryKey: ["account"] })
        window.location.assign(result.credentialsReset ? `/account?credentialsReset=1&next=${encodeURIComponent(next)}` : next)
      })
      .catch((verificationError: Error) => setError(verificationError.message))
  }, [next, queryClient, token])

  function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError("")
    if (signup && !usePassword) passkeyAuth.mutate()
    else passwordAuth.mutate()
  }

  function requestSignInLink() {
    if (!email) {
      setError("Enter your email address first.")
      return
    }
    setError("")
    requestLink.mutate()
  }

  function switchMode() {
    setMode(mode === "signin" ? "signup" : "signin")
    setUsePassword(false)
    setError("")
  }

  const signup = mode === "signup"
  const passkeys = passkeysSupported()
  const showPassword = !signup || usePassword || !passkeys
  const busy = passwordAuth.isPending || passkeyAuth.isPending

  return (
    <main id="main-content" className="mx-auto flex min-h-dvh w-full max-w-sm flex-col justify-center gap-8 px-4 py-10">
      <div className="flex flex-col items-center gap-4 text-center">
        <Logo withWordmark={false} className="size-12" />
        <div>
          <h1 id="sign-in-title" className="text-3xl font-semibold tracking-tight text-balance">{signup ? "Create your account" : "Split it. Settle it. Stay friends."}</h1>
          <p className="mt-2 text-muted-foreground">{signup ? "Pay up, bro. You can verify your email later with a sign-in link." : "Pay up, bro. Sign in with your password or an emailed one-time link."}</p>
        </div>
      </div>
      {token && !error ? (
        <p role="status" className="text-center text-sm text-muted-foreground">Verifying your sign-in link…</p>
      ) : (
        <div className="flex flex-col gap-6">
          {!signup && passkeys && (
            <Button type="button" size="lg" className="h-11 w-full" disabled={busy} onClick={() => { setError(""); passkeyAuth.mutate() }}>
              <KeyRound data-icon="inline-start" />{passkeyAuth.isPending ? "Waiting for passkey…" : "Sign in with passkey"}
            </Button>
          )}
          <form onSubmit={submit} aria-labelledby="sign-in-title">
            <FieldGroup>
              {signup && (
                <Field>
                  <FieldLabel htmlFor="sign-in-name">Name</FieldLabel>
                  <Input id="sign-in-name" name="name" autoComplete="name" value={name} onChange={(event) => setName(event.target.value)} required maxLength={100} className="h-11" />
                </Field>
              )}
              <Field>
                <FieldLabel htmlFor="sign-in-email">Email address</FieldLabel>
                <Input
                  id="sign-in-email"
                  name="email"
                  type="email"
                  autoComplete="username"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                  required
                  autoFocus
                  className="h-11"
                />
              </Field>
              {showPassword && (
                <Field>
                  <FieldLabel htmlFor="sign-in-password">Password</FieldLabel>
                  <Input
                    id="sign-in-password"
                    name="password"
                    type="password"
                    autoComplete={signup ? "new-password" : "current-password"}
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                    required
                    minLength={signup ? 15 : undefined}
                    maxLength={signup ? 128 : undefined}
                    aria-describedby={signup ? "password-hint" : undefined}
                    className="h-11"
                  />
                  {signup && <FieldDescription id="password-hint">At least 15 characters. A passphrase of a few random words works well.</FieldDescription>}
                </Field>
              )}
              {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
              <Button type="submit" size="lg" variant={signup && !showPassword ? "default" : "secondary"} className="h-11 w-full" disabled={busy}>
                {signup && !showPassword
                  ? <><KeyRound data-icon="inline-start" />{passkeyAuth.isPending ? "Waiting for passkey…" : "Create passkey"}</>
                  : passwordAuth.isPending ? (signup ? "Creating account…" : "Signing in…") : signup ? "Create account" : "Sign in"}
              </Button>
              {signup && passkeys && (
                <button type="button" onClick={() => { setUsePassword(!usePassword); setError("") }} className="min-h-11 self-center text-sm font-medium text-muted-foreground underline underline-offset-4 hover:text-foreground">
                  {usePassword ? "Use a passkey instead" : "Use a password instead"}
                </button>
              )}
              {!signup && (
                <button type="button" onClick={requestSignInLink} className="min-h-11 self-center text-sm font-medium text-muted-foreground underline underline-offset-4 hover:text-foreground">
                  Forgot password?
                </button>
              )}
            </FieldGroup>
          </form>
          {developmentLink ? (
            <div role="status" className="rounded-2xl border border-border bg-card p-4 text-sm">
              <p className="flex items-center gap-2 font-medium"><Check aria-hidden="true" className="text-owed" /> Sign-in link ready for local development.</p>
              <a className="mt-2 inline-flex min-h-11 items-center gap-2 font-medium text-primary underline underline-offset-4" href={developmentLink}>
                Continue to PayUp <ArrowRight aria-hidden="true" />
              </a>
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {linkSent && <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><Check aria-hidden="true" className="text-owed" /> If email delivery is configured, a sign-in link is on its way.</p>}
              <Button type="button" variant="outline" size="lg" className="h-11 w-full" disabled={requestLink.isPending} onClick={requestSignInLink}>
                {requestLink.isPending ? "Sending link…" : linkSent ? "Send another sign-in link" : "Email me a sign-in link"}
              </Button>
            </div>
          )}
          <p className="text-center text-sm text-muted-foreground">
            {signup ? "Already have an account?" : "New here?"}{" "}
            <button type="button" onClick={switchMode} className="min-h-11 font-medium text-foreground underline underline-offset-4">
              {signup ? "Sign in" : "Create an account"}
            </button>
          </p>
        </div>
      )}
      <p className="text-center text-sm text-muted-foreground">
        Need the API reference? <Link to="/docs" className="font-medium text-foreground underline underline-offset-4">View API docs</Link>
      </p>
    </main>
  )
}
