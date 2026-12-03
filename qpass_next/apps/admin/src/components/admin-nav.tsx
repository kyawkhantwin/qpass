import Link from "next/link"
import { SignOutButton } from "@qms/ui/components/sign-out-button"
import type { BranchScope } from "@/features/branch-scope/branch-scope"

export function AdminNav({ scope }: { scope: BranchScope }) {
  return (
    <header className="flex flex-wrap items-center justify-between gap-4 border-b border-border pb-4">
      <nav aria-label="Administration" className="flex flex-wrap items-center gap-4 text-sm font-medium">
        <Link href="/overview">Overview</Link>
        {scope.superAdmin && <Link href="/branches">Branches</Link>}
        <Link href="/services">Services</Link>
        <Link href="/counters">Counters</Link>
        <Link href="/users">Users</Link>
        <Link href="/queue">Queue management</Link>
        <Link href="/reports">Reports</Link>
        <Link href="/profile">Profile</Link>
      </nav>
      <SignOutButton csrf={scope.csrf} />
    </header>
  )
}
