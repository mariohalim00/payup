import { useEffect, useRef, useState } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowRight, Check } from "lucide-react"
import { api } from "../api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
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
    <main id="main-content" className="mx-auto flex min-h-dvh w-full max-w-lg flex-col justify-center px-4 py-10">
      <Card>
        <CardHeader>
          <p className="text-sm font-semibold text-muted-foreground">PayUp</p>
          <CardTitle id="sign-in-title" className="text-2xl">Sign in to your shared expenses</CardTitle>
          <CardDescription>We’ll email you a secure, one-time sign-in link. No password to remember.</CardDescription>
        </CardHeader>
        <CardContent>
          {token && !error ? (
            <p role={error ? "alert" : "status"} className="text-sm text-muted-foreground">
              {error || "Verifying your sign-in link…"}
            </p>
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
                  />
                </Field>
                {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
                {developmentLink ? (
                  <div role="status" className="rounded-lg border border-border bg-muted p-4 text-sm">
                    <p className="flex items-center gap-2 font-medium"><Check aria-hidden="true" /> Sign-in link ready for local development.</p>
                    <a className="mt-2 inline-flex min-h-11 items-center gap-2 font-medium underline underline-offset-4" href={developmentLink}>
                      Continue to PayUp <ArrowRight aria-hidden="true" />
                    </a>
                  </div>
                ) : (
                  <>
                    {linkSent && <p role="status" className="text-sm text-muted-foreground">If email delivery is configured, a sign-in link is on its way.</p>}
                    <Button type="submit" className="min-h-11 w-full" disabled={requestLink.isPending}>
                      {requestLink.isPending ? "Sending link…" : linkSent ? "Send another sign-in link" : "Email me a sign-in link"}
                    </Button>
                  </>
                )}
              </FieldGroup>
            </form>
          )}
          <p className="mt-6 text-sm text-muted-foreground">
            Need the API reference? <Link to="/docs" className="font-medium text-foreground underline underline-offset-4">View API docs</Link>
          </p>
        </CardContent>
      </Card>
    </main>
  )
}
