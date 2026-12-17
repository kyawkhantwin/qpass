"use client"

import { useMutation } from "@tanstack/react-query"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { activateDisplay, displaySetupSchema } from "@qms/api-client/endpoints/display"
import { Button } from "@qms/ui/components/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@qms/ui/components/card"
import { Input } from "@qms/ui/components/input"

export function SetupForm({ destination }: { destination: "/" | "/queue" }) {
  const form = useForm({ resolver: zodResolver(displaySetupSchema), defaultValues: { code: "" } })
  const mutation = useMutation({ mutationFn: activateDisplay, gcTime: 0 })
  return (
    <main className="qpass-tv-setup mx-auto grid min-h-[calc(100svh-var(--qpass-footer-height,0px))] max-w-lg content-center px-6 py-10">
      <Card>
        <CardHeader>
          <CardTitle className="text-3xl">Display setup</CardTitle>
          <CardDescription>
            Enter the one-time setup code provided by your queue administrator to connect this screen to its
            branch.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="grid gap-4"
            onSubmit={form.handleSubmit(async (value) => {
              try {
                await mutation.mutateAsync(value)
                window.location.replace(destination)
              } catch (error) {
                form.setError("root", { message: error instanceof Error ? error.message : "Setup failed." })
              } finally {
                mutation.reset()
              }
            })}
          >
            <label htmlFor="setup-code" className="grid gap-2 text-sm font-medium">
              Display setup code
              <Input
                id="setup-code"
                type="password"
                autoComplete="off"
                required
                aria-invalid={Boolean(form.formState.errors.code)}
                {...form.register("code")}
              />
            </label>
            {form.formState.errors.code && <p role="alert">Enter the full installer setup code.</p>}
            {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
            <Button type="submit" loading={mutation.isPending}>
              Activate display
            </Button>
          </form>
        </CardContent>
      </Card>
    </main>
  )
}
