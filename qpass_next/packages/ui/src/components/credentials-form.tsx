"use client"

import { useForm, type Resolver } from "react-hook-form"
import { Button } from "./button"
import { Input } from "./input"

export type Credentials = { username: string; password: string }

export function CredentialsForm({
  title,
  resolver,
  onSubmit,
  action,
  initialError,
}: {
  title: string
  resolver: Resolver<Credentials>
  onSubmit: (values: Credentials) => Promise<void>
  action?: string
  initialError?: string
}) {
  const form = useForm<Credentials>({ resolver, defaultValues: { username: "", password: "" } })
  const errors = form.formState.errors
  return (
    <main className="grid min-h-[calc(100svh-var(--qpass-footer-height,0px))] place-items-center px-5 py-10">
      <div className="grid w-full max-w-md gap-6 rounded-xl border border-border bg-card p-6 text-card-foreground sm:p-8">
        <div className="grid gap-2">
          <p className="text-sm font-medium text-primary">QPass</p>
          <h1 className="text-3xl font-semibold tracking-tight">{title}</h1>
          <p className="text-sm text-muted-foreground">Sign in with your staff account.</p>
        </div>
        <form
          method="post"
          action={action}
          className="grid gap-4"
          noValidate
          onSubmit={form.handleSubmit(async (values) => {
            form.clearErrors("root")
            try {
              await onSubmit(values)
            } catch (error) {
              form.setError("root", {
                message: error instanceof Error ? error.message : "Sign-in failed. Try again.",
              })
            }
          })}
        >
          <label className="grid gap-1 text-sm font-medium" htmlFor="username">
            Username
            <Input
              id="username"
              autoComplete="username"
              required
              aria-invalid={Boolean(errors.username)}
              aria-describedby={errors.username ? "username-error" : undefined}
              {...form.register("username")}
            />
          </label>
          {errors.username && (
            <p id="username-error" role="alert" className="text-sm text-destructive">
              Enter your username.
            </p>
          )}
          <label className="grid gap-1 text-sm font-medium" htmlFor="password">
            Password
            <Input
              id="password"
              type="password"
              autoComplete="current-password"
              required
              aria-invalid={Boolean(errors.password)}
              aria-describedby={errors.password ? "password-error" : undefined}
              {...form.register("password")}
            />
          </label>
          {errors.password && (
            <p id="password-error" role="alert" className="text-sm text-destructive">
              Enter your password.
            </p>
          )}
          {(errors.root || initialError) && (
            <p role="alert" className="text-sm text-destructive">
              {errors.root?.message ?? initialError}
            </p>
          )}
          <Button type="submit" className="w-full" loading={form.formState.isSubmitting}>
            {form.formState.isSubmitting ? "Signing in…" : "Sign in"}
          </Button>
        </form>
      </div>
    </main>
  )
}
