"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { zodResolver } from "@hookform/resolvers/zod"
import { signIn } from "@qms/api-client/endpoints/auth"
import { loginSchema } from "@qms/contracts/auth/login.schema"
import { CredentialsForm } from "@qms/ui/components/credentials-form"

export function CashierLoginForm() {
  const client = useQueryClient()
  const mutation = useMutation({ mutationFn: signIn, gcTime: 0 })
  return (
    <CredentialsForm
      title="Counter Portal"
      resolver={zodResolver(loginSchema)}
      onSubmit={async (values) => {
        await mutation.mutateAsync(values)
        client.clear()
        window.location.replace("/counter")
      }}
    />
  )
}
