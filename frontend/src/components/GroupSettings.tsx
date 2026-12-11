import { useEffect, useState } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Settings2, Trash2 } from "lucide-react"
import { api, type Group } from "@/api"
import { CurrencyPicker } from "@/components/CurrencyPicker"
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
import { Separator } from "@/components/ui/separator"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"

function fractionDigits(code: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency: code }).resolvedOptions().maximumFractionDigits ?? 2
  } catch {
    return -1
  }
}

type GroupSettingsProps = {
  group: Group
  onDeleted: () => void
}

export function GroupSettings({ group, onDeleted }: GroupSettingsProps) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [currency, setCurrency] = useState(group.currency)
  const [confirmCurrency, setConfirmCurrency] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const isOwner = group.currentMemberId === group.ownerId

  useEffect(() => {
    if (open) setCurrency(group.currency)
  }, [group.currency, open])

  const updateCurrency = useMutation({
    mutationFn: (nextCurrency: string) => api.updateGroupCurrency(group.id, nextCurrency),
    onSuccess: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["groups"] }),
        queryClient.invalidateQueries({ queryKey: ["expenses", group.id] }),
        queryClient.invalidateQueries({ queryKey: ["balances", group.id] }),
        queryClient.invalidateQueries({ queryKey: ["reimbursements", group.id] }),
        queryClient.invalidateQueries({ queryKey: ["settlements", group.id] }),
      ])
      setConfirmCurrency(false)
      setOpen(false)
    },
  })

  const deleteGroup = useMutation({
    mutationFn: () => api.deleteGroup(group.id),
    onSuccess: () => {
      setConfirmDelete(false)
      onDeleted()
      for (const key of ["expenses", "balances", "settlements", "reimbursements", "receipt-drafts"]) {
        queryClient.removeQueries({ queryKey: [key, group.id] })
      }
      void queryClient.invalidateQueries({ queryKey: ["groups"] })
    },
  })

  if (!isOwner) return null

  const currentDigits = fractionDigits(group.currency)
  const sameScale = (code: string) => fractionDigits(code) === currentDigits

  return (
    <>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger render={<Button variant="outline" className="min-h-11" />}>
          <Settings2 data-icon="inline-start" /> Settings
        </DialogTrigger>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Group settings</DialogTitle>
            <DialogDescription>Manage the group currency or permanently delete this group.</DialogDescription>
          </DialogHeader>
          <FieldGroup className="gap-6">
            <Field>
              <FieldLabel htmlFor="group-currency">Currency</FieldLabel>
              <CurrencyPicker id="group-currency" value={currency} onChange={setCurrency} filter={sameScale} />
              <FieldDescription>
                Changing currency only relabels recorded expenses and reimbursements; amounts keep the same numbers and are not converted. Only currencies with the same number of decimal places are available.
              </FieldDescription>
              {updateCurrency.error && <p role="alert" className="text-sm text-destructive">{updateCurrency.error.message}</p>}
            </Field>
            <Button
              type="button"
              variant="outline"
              className="min-h-11 self-start"
              disabled={!currency || currency === group.currency || updateCurrency.isPending}
              onClick={() => {
                updateCurrency.reset()
                setConfirmCurrency(true)
              }}
            >
              Change currency
            </Button>
            <Separator />
            <Field>
              <FieldLabel className="text-owes">Delete group</FieldLabel>
              <FieldDescription>This permanently removes the group, its expenses, settlements, invitations, and receipt drafts.</FieldDescription>
              {deleteGroup.error && <p role="alert" className="text-sm text-destructive">{deleteGroup.error.message}</p>}
            </Field>
            <Button
              type="button"
              variant="destructive"
              className="min-h-11 self-start"
              disabled={deleteGroup.isPending}
              onClick={() => {
                deleteGroup.reset()
                setConfirmDelete(true)
              }}
            >
              <Trash2 data-icon="inline-start" /> Delete group
            </Button>
          </FieldGroup>
          <DialogFooter>
            <Button type="button" variant="outline" className="min-h-11" onClick={() => setOpen(false)}>Close</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog open={confirmCurrency} onOpenChange={setConfirmCurrency}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Change the group currency to {currency}?</AlertDialogTitle>
            <AlertDialogDescription>
              Existing expense and settlement amounts will keep the same numbers and be relabeled as {currency}. No exchange-rate conversion will happen.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {updateCurrency.error && <p role="alert" className="text-sm text-destructive">{updateCurrency.error.message}</p>}
          <AlertDialogFooter>
            <AlertDialogCancel disabled={updateCurrency.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              disabled={updateCurrency.isPending}
              onClick={() => updateCurrency.mutate(currency)}
            >
              {updateCurrency.isPending ? "Updating…" : "Confirm currency change"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete {group.name}?</AlertDialogTitle>
            <AlertDialogDescription>
              This permanently deletes the group and all its expenses, settlements, invitations, receipt drafts, and members. This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {deleteGroup.error && <p role="alert" className="text-sm text-destructive">{deleteGroup.error.message}</p>}
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleteGroup.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={deleteGroup.isPending}
              onClick={() => deleteGroup.mutate()}
            >
              {deleteGroup.isPending ? "Deleting…" : "Delete group"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
