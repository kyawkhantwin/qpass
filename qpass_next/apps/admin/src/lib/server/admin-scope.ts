import "server-only"

import { redirect } from "next/navigation"
import { readSession } from "@qms/auth/server/session"
import type { BranchScope } from "@/features/branch-scope/branch-scope"

export async function requireAdminScope(): Promise<BranchScope> {
  const session = await readSession("admin")
  if (!session || session.principal.actor_type !== "USER") redirect("/login")
  return {
    actor: session.principal.id,
    assignedBranch: session.principal.branch_id,
    superAdmin: session.principal.role === "SUPER_ADMIN",
    csrf: session.csrf,
  }
}
