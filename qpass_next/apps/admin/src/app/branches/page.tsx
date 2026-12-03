import { Suspense } from "react"
import { redirect } from "next/navigation"
import { readSession } from "@qms/auth/server/session"
import { BranchesView } from "@/features/branches/branches-view"

export default async function BranchesPage() {
  const session = await readSession("admin")
  if (!session || session.principal.actor_type !== "USER") redirect("/login")
  if (session.principal.role !== "SUPER_ADMIN") redirect("/overview")
  return <Suspense fallback={<p role="status">Loading branches…</p>}><BranchesView scope={session.principal.id} csrf={session.csrf} /></Suspense>
}
