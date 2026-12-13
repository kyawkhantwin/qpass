"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { zodResolver } from "@hookform/resolvers/zod"
import { signIn } from "@qms/api-client/endpoints/auth"
import { loginSchema } from "@qms/contracts/auth/login.schema"
import { CredentialsForm } from "@qms/ui/components/credentials-form"

export function AdminLoginForm({ failed = false }: { failed?: boolean }) {
  const client = useQueryClient()
  const mutation = useMutation({ mutationFn: signIn, gcTime: 0 })
  return (
    <CredentialsForm
      title="Admin Portal"
      action="/api/auth/login"
      initialError={failed ? "Sign-in failed. Check your credentials and try again." : undefined}
      resolver={zodResolver(loginSchema)}
      onSubmit={async (values) => {
        await mutation.mutateAsync(values)
        client.clear()
        window.location.replace("/overview")
      }}
    />
  )
}
