"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { signOut } from "@qms/api-client/endpoints/auth"
import { Button } from "./button"

export function SignOutButton({ csrf }: { csrf: string }) {
  const client = useQueryClient()
  const mutation = useMutation({
    mutationFn: () => signOut(csrf),
    onSuccess: async () => {
      await client.cancelQueries()
      client.clear()
      window.location.replace("/login")
    },
  })
  return <div><Button variant="outline" onClick={() => mutation.mutate()} disabled={mutation.isPending}>Sign out</Button>{mutation.isError && <p role="alert">Sign-out failed. Try again.</p>}</div>
}
