import { useEffect, useRef, useState } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowRight, Check } from "lucide-react"
import { api } from "../api"
import { Button } from "@/components/ui/button"
import { Logo } from "@/components/Logo"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

function safeReturnTo(value: string) {
  return value.startsWith("/") && !value.startsWith("//") && !value.includes("\\") ? value : "/"
}

export default function LoginPage({ returnTo = "/" }: { returnTo?: string }) {
  const queryClient = useQueryClient()
  const [email, setEmail] = useState("")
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

  useEffect(() => {
    if (!token || verificationStarted.current) return
    verificationStarted.current = true
    api.verifyMagicLink(token)
      .then(async () => {
        await queryClient.invalidateQueries({ queryKey: ["account"] })
        window.location.assign(next)
      })
      .catch((verificationError: Error) => setError(verificationError.message))
  }, [next, queryClient, token])

  function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError("")
    requestLink.mutate()
  }

  return (
    <main id="main-content" className="mx-auto flex min-h-dvh w-full max-w-sm flex-col justify-center gap-8 px-4 py-10">
      <div className="flex flex-col items-center gap-4 text-center">
        <Logo withWordmark={false} className="size-12" />
        <div>
          <h1 id="sign-in-title" className="text-3xl font-semibold tracking-tight text-balance">Split it. Settle it. Stay friends.</h1>
          <p className="mt-2 text-muted-foreground">Pay up, bro. We’ll email you a one-time sign-in link. No password to remember.</p>
        </div>
      </div>
      {token && !error ? (
        <p role="status" className="text-center text-sm text-muted-foreground">Verifying your sign-in link…</p>
      ) : (
        <form onSubmit={submit} aria-labelledby="sign-in-title">
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="sign-in-email">Email address</FieldLabel>
              <Input
                id="sign-in-email"
                name="email"
                type="email"
                autoComplete="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                required
                autoFocus
                className="h-11"
              />
            </Field>
            {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
            {developmentLink ? (
              <div role="status" className="rounded-2xl border border-border bg-card p-4 text-sm">
                <p className="flex items-center gap-2 font-medium"><Check aria-hidden="true" className="text-owed" /> Sign-in link ready for local development.</p>
                <a className="mt-2 inline-flex min-h-11 items-center gap-2 font-medium text-primary underline underline-offset-4" href={developmentLink}>
                  Continue to PayUp <ArrowRight aria-hidden="true" />
                </a>
              </div>
            ) : (
              <>
                {linkSent && <p role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><Check aria-hidden="true" className="text-owed" /> If email delivery is configured, a sign-in link is on its way.</p>}
                <Button type="submit" size="lg" className="h-11 w-full" disabled={requestLink.isPending}>
                  {requestLink.isPending ? "Sending link…" : linkSent ? "Send another sign-in link" : "Email me a sign-in link"}
                </Button>
              </>
            )}
          </FieldGroup>
        </form>
      )}
      <p className="text-center text-sm text-muted-foreground">
        Need the API reference? <Link to="/docs" className="font-medium text-foreground underline underline-offset-4">View API docs</Link>
      </p>
    </main>
  )
}
