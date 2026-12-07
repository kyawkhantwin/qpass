import "server-only"

import { createHmac, timingSafeEqual } from "node:crypto"
import { cookies } from "next/headers"
import { redirect } from "next/navigation"
import { readSession } from "@qms/auth/server/session"

const cookieName = process.env.NODE_ENV === "production" ? "__Host-qms_management_access" : "qms_management_access"

function accessToken(csrf: string) {
  const key = process.env.SESSION_ENCRYPTION_KEY
  if (!key) throw new Error("SESSION_ENCRYPTION_KEY is required")
  return createHmac("sha256", key).update(`management-access:${csrf}`).digest("hex")
}

export async function hasManagementAccess(csrf: string) {
  const supplied = (await cookies()).get(cookieName)?.value
  const expected = accessToken(csrf)
  return Boolean(supplied && /^[a-f0-9]{64}$/.test(supplied) && timingSafeEqual(Buffer.from(supplied), Buffer.from(expected)))
}

async function unlock(destination: "/branches" | "/services", formData: FormData) {
  "use server"

  const session = await readSession("admin")
  if (!session || session.principal.actor_type !== "USER") redirect("/login")
  if (destination === "/branches" && session.principal.role !== "SUPER_ADMIN") redirect("/overview")
  if (formData.get("password") !== "utsmm1234") redirect(`${destination}?access=denied`)

  ;(await cookies()).set(cookieName, accessToken(session.csrf), {
    httpOnly: true,
    sameSite: "lax",
    secure: process.env.NODE_ENV === "production",
    path: "/",
  })
  redirect(destination)
}

export function ProtectedManagementGate({ destination, denied }: { destination: "/branches" | "/services"; denied: boolean }) {
  return (
    <section className="mx-auto max-w-md space-y-4 py-8">
      <h1 className="text-2xl font-semibold">Password required</h1>
      <p className="text-sm text-muted-foreground">Enter the password to access this page.</p>
      {denied && <p role="alert" className="text-sm text-destructive">Incorrect password. Try again.</p>}
      <form action={unlock.bind(null, destination)} className="space-y-4">
        <label htmlFor="management-password" className="block text-sm font-medium">Password</label>
        <input id="management-password" name="password" type="password" required autoComplete="current-password" className="w-full rounded-md border border-input bg-background px-3 py-2" />
        <button type="submit" className="rounded-md bg-primary px-4 py-2 text-primary-foreground">Unlock</button>
      </form>
    </section>
  )
}
