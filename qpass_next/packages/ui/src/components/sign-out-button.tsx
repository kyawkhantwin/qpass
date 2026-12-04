"use client"

import { Button } from "./button"

export function SignOutButton({
  onSignOut,
  pending = false,
  error,
}: {
  onSignOut: () => void
  pending?: boolean
  error?: string
}) {
  return (
    <div className="grid justify-items-end gap-1">
      <Button variant="outline" onClick={onSignOut} loading={pending}>
        {pending ? "Signing out…" : "Sign out"}
      </Button>
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      )}
    </div>
  )
}
