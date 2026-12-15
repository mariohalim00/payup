import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { api } from "../api"
import { Button } from "@/components/ui/button"
import { Logo } from "@/components/Logo"

export default function InvitePage() {
  const { token } = useParams({ from: "/invite/$token" })
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const accept = useMutation({
    mutationFn: () => api.acceptInvite(token),
    onSuccess: async (group) => {
      await queryClient.invalidateQueries({ queryKey: ["groups"] })
      await navigate({ to: "/groups/$groupId", params: { groupId: group.id } })
    },
  })

  return (
    <main id="main-content" className="mx-auto flex min-h-dvh w-full max-w-sm flex-col justify-center gap-8 px-4 py-10 text-center">
      <div className="flex flex-col items-center gap-4">
        <Logo withWordmark={false} className="size-12" />
        <div>
          <h1 className="text-3xl font-semibold tracking-tight">You’re invited to a group</h1>
          <p className="mt-2 text-muted-foreground">Join to see the group’s expenses and balances, and pay up (or get paid).</p>
        </div>
      </div>
      <div className="flex flex-col gap-3">
        {accept.error && <p role="alert" className="text-sm text-destructive">{accept.error.message}</p>}
        <Button size="lg" className="h-11" disabled={accept.isPending} onClick={() => accept.mutate()}>
          {accept.isPending ? "Joining group…" : "Accept invitation"}
        </Button>
        <Link to="/" className="inline-flex min-h-11 items-center justify-center text-sm text-muted-foreground hover:text-foreground">Not now</Link>
        <p className="text-sm text-muted-foreground">Invitations expire after seven days and can only be accepted once.</p>
      </div>
    </main>
  )
}
