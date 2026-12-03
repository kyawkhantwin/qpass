"use client"

import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { passwordFormSchema } from "@qms/contracts/auth/login.schema"
import { changePassword } from "@qms/api-client/endpoints/auth"
import { Card, CardContent, CardHeader, CardTitle } from "@qms/ui/components/card"
import { Input } from "@qms/ui/components/input"
import { Button } from "@qms/ui/components/button"

export function PasswordForm({ csrf }: { csrf: string }) {
  const client = useQueryClient()
  const form = useForm({ resolver: zodResolver(passwordFormSchema), defaultValues: { current_password: "", new_password: "", confirmation: "" } })
  const mutation = useMutation({ gcTime: 0, mutationFn: changePassword })
  const fields = [
    ["current_password", "Current password", "current-password"],
    ["new_password", "New password", "new-password"],
    ["confirmation", "Confirm new password", "new-password"],
  ] as const
  return <Card className="max-w-lg"><CardHeader><CardTitle>Change password</CardTitle></CardHeader><CardContent>
    <form className="grid gap-4" noValidate onSubmit={form.handleSubmit(async ({ current_password, new_password }) => {
      try {
        await mutation.mutateAsync({ csrf, current_password, new_password })
        await client.cancelQueries()
        client.clear()
        window.location.replace("/login")
      } catch (error) {
        form.setError("root", { message: error instanceof Error ? error.message : "Password change failed." })
      } finally {
        mutation.reset()
      }
    })}>
      {fields.map(([field, label, autoComplete]) => {
        const error = form.formState.errors[field]
        return <label className="grid gap-1" key={field}>{label}
          <Input required type="password" autoComplete={autoComplete} aria-invalid={Boolean(error)} aria-describedby={error ? field + "-error" : undefined} {...form.register(field)} />
          {error && <span id={field + "-error"} role="alert">{error.message}</span>}
        </label>
      })}
      {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
      <Button type="submit" disabled={form.formState.isSubmitting}>Change password</Button>
    </form>
  </CardContent></Card>
}
