"use client"

import { useMutation } from "@tanstack/react-query"
import { useForm } from "react-hook-form"
import { adminApi } from "@qms/api-client/endpoints/admin"
import { Button } from "@qms/ui/components/button"
import { Card, CardContent, CardHeader, CardTitle } from "@qms/ui/components/card"
import { Input } from "@qms/ui/components/input"
import { BranchScopeView, type BranchScope } from "@/features/branch-scope/branch-scope"

export function DisplayPairing({ scope }: { scope: BranchScope }) {
  return (
    <BranchScopeView scope={scope}>
      {(branchId) => <PairingForm key={branchId} branchId={branchId} csrf={scope.csrf} />}
    </BranchScopeView>
  )
}

function PairingForm({ branchId, csrf }: { branchId: string; csrf: string }) {
  const form = useForm({ defaultValues: { name: "" } })
  const pairing = useMutation({
    mutationFn: (name: string) => adminApi.pairDisplay(branchId, name, csrf),
    gcTime: 0,
  })
  return (
    <Card className="max-w-xl">
      <CardHeader><CardTitle>Pair a TV display</CardTitle></CardHeader>
      <CardContent className="space-y-4">
        <form className="grid gap-3" onSubmit={form.handleSubmit(({ name }) => pairing.mutate(name.trim()))}>
          <label className="grid gap-2">
            Display name
            <Input required maxLength={100} placeholder="Lobby TV" {...form.register("name", {
              validate: (value) => Boolean(value.trim()) || "Enter a display name.",
            })} />
          </label>
          {form.formState.errors.name && <p role="alert">{form.formState.errors.name.message}</p>}
          <Button type="submit" loading={pairing.isPending}>Generate setup code</Button>
        </form>
        {pairing.isError && <p role="alert">{pairing.error.message}</p>}
        {pairing.data && (
          <div className="space-y-2 rounded-lg border border-border bg-muted p-4" role="status">
            <p>Enter this code on the TV setup screen. It expires in 10 minutes and can be used once.</p>
            <code className="block break-all select-all">{pairing.data.data.code}</code>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
