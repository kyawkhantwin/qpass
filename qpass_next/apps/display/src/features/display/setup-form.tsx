"use client"

import { useMutation } from "@tanstack/react-query"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { activateDisplay, displaySetupSchema } from "@qms/api-client/endpoints/display"
import { Button } from "@qms/ui/components/button"

export function SetupForm() {
  const form = useForm({ resolver: zodResolver(displaySetupSchema), defaultValues: { code: "" } })
  const mutation = useMutation({ mutationFn: activateDisplay, gcTime: 0 })
  return (
    <main className="mx-auto grid min-h-svh max-w-md content-center gap-6 px-6">
      <h1 className="text-3xl font-semibold">Display setup</h1>
      <form className="grid gap-4" onSubmit={form.handleSubmit(async (value) => {
        try {
          await mutation.mutateAsync(value)
          window.location.replace("/")
        } catch (error) {
          form.setError("root", { message: error instanceof Error ? error.message : "Setup failed." })
        } finally {
          mutation.reset()
        }
      })}>
        <label htmlFor="setup-code">Installer setup code</label>
        <input id="setup-code" className="rounded-md border border-border p-2" type="password" autoComplete="off" required {...form.register("code")} />
        {form.formState.errors.code && <p role="alert">Enter the full installer setup code.</p>}
        {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
        <Button type="submit" disabled={form.formState.isSubmitting}>Activate display</Button>
      </form>
    </main>
  )
}
