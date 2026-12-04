"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { signOut } from "@qms/api-client/endpoints/auth"

export function useSignOut(csrf: string) {
  const client = useQueryClient()
  const mutation = useMutation({
    mutationFn: () => signOut(csrf),
    onSuccess: async () => {
      await client.cancelQueries()
      client.clear()
      window.location.replace("/login")
    },
  })
  return { signOut: () => mutation.mutate(), pending: mutation.isPending, error: mutation.error?.message }
}
