import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import { ArrowLeft, Users } from "lucide-react"
import { api } from "../api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"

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
    <main id="main-content" className="mx-auto flex min-h-dvh w-full max-w-xl flex-col justify-center px-4 py-10">
      <Link to="/" className="mb-4 inline-flex min-h-11 items-center gap-2 text-sm text-muted-foreground">
        <ArrowLeft aria-hidden="true" /> PayUp
      </Link>
      <Card>
        <CardHeader>
          <Users aria-hidden="true" className="size-6 text-muted-foreground" />
          <CardTitle>Join a shared expense group</CardTitle>
          <CardDescription>Accept this invitation to see the group’s expenses and balances.</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-col gap-3">
          {accept.error && <p role="alert" className="text-sm text-destructive">{accept.error.message}</p>}
          <Button className="min-h-11" disabled={accept.isPending} onClick={() => accept.mutate()}>
            {accept.isPending ? "Joining group…" : "Accept invitation"}
          </Button>
          <p className="text-sm text-muted-foreground">Invitations expire after seven days and can only be accepted once.</p>
        </CardContent>
      </Card>
    </main>
  )
}
