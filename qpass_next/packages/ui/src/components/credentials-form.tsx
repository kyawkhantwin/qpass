"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"
import { zodResolver } from "@hookform/resolvers/zod"
import { useForm } from "react-hook-form"
import type { z } from "zod"
import { ApiError } from "@qms/api-client/core/error"
import { signIn } from "@qms/api-client/endpoints/auth"
import { loginSchema } from "@qms/contracts/auth/login.schema"
import { Button } from "./button"
import { Input } from "./input"

export function CredentialsForm({ title, destination }: { title: string; destination: string }) {
  const queryClient = useQueryClient()
  const form = useForm<z.input<typeof loginSchema>>({ resolver: zodResolver(loginSchema), defaultValues: { username: "", password: "" } })
  const mutation = useMutation({ mutationFn: signIn, gcTime: 0 })
  const errors = form.formState.errors
  return (
    <main className="mx-auto flex min-h-svh w-full max-w-sm flex-col justify-center gap-6 px-6">
      <h1 className="text-3xl font-semibold">{title}</h1>
      <form className="grid gap-4" noValidate onSubmit={form.handleSubmit(async (values) => {
        try {
          await mutation.mutateAsync(values)
          queryClient.clear()
          window.location.replace(destination)
        } catch (error) {
          form.setError("root", { message: error instanceof ApiError ? error.message : "Sign-in failed. Try again." })
        } finally {
          mutation.reset()
        }
      })}>
        <label className="grid gap-1" htmlFor="username">
          Username
          <Input id="username" autoComplete="username" required aria-invalid={Boolean(errors.username)} aria-describedby={errors.username ? "username-error" : undefined} {...form.register("username")} />
        </label>
        {errors.username && <p id="username-error" role="alert">Enter your username.</p>}
        <label className="grid gap-1" htmlFor="password">
          Password
          <Input id="password" type="password" autoComplete="current-password" required aria-invalid={Boolean(errors.password)} aria-describedby={errors.password ? "password-error" : undefined} {...form.register("password")} />
        </label>
        {errors.password && <p id="password-error" role="alert">Enter your password.</p>}
        {errors.root && <p role="alert">{errors.root.message}</p>}
        <Button type="submit" disabled={form.formState.isSubmitting}>{form.formState.isSubmitting ? "Signing in…" : "Sign in"}</Button>
      </form>
    </main>
  )
}
