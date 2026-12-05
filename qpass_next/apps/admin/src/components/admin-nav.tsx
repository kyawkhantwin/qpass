"use client"

import Link from "next/link"
import { usePathname } from "next/navigation"
import { useEffect, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { parseAsInteger, parseAsString, useQueryStates } from "nuqs"
import { branchesApi } from "@qms/api-client/endpoints/branches"
import { issueRealtimeTicket } from "@qms/api-client/endpoints/display"
import { createRealtimeConnection } from "@qms/realtime/client"
import { setRealtimeStatus, useRealtimeStatus } from "@qms/realtime/status"
import { Button } from "@qms/ui/components/button"
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@qms/ui/components/sheet"
import { SignOutButton } from "@qms/ui/components/sign-out-button"
import { useSignOut } from "@qms/auth/client/use-sign-out"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"
import { ConnectionIndicator } from "@qms/ui/patterns/connection-indicator"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@qms/ui/components/select"
import { cn } from "@qms/ui/lib/utils"
import type { BranchScope } from "@/features/branch-scope/branch-scope"

export function AdminNav({ scope }: { scope: BranchScope }) {
  const pathname = usePathname()
  const client = useQueryClient()
  const signOut = useSignOut(scope.csrf)
  const realtimeStatus = useRealtimeStatus((state) => state.status)
  const [mobileOpen, setMobileOpen] = useState(false)
  const [branchParams, setBranchParams] = useQueryStates({
    branch: parseAsString.withDefault(""),
    branchPage: parseAsInteger.withDefault(1),
    page: parseAsInteger.withDefault(1),
  })
  const branchPage = Math.min(1_000_000, Math.max(1, branchParams.branchPage))
  const branches = useQuery({
    queryKey: ["branch-picker", scope.actor, branchPage],
    queryFn: ({ signal }) => branchesApi.list(branchPage, 100, signal),
    enabled: scope.superAdmin,
    staleTime: 60_000,
  })
  const branchOptions = branches.data?.data ?? []
  const branchId = scope.superAdmin
    ? branchParams.branch
      ? branchOptions.find((branch) => branch.id === branchParams.branch)?.id
      : branchOptions[0]?.id
    : scope.assignedBranch
  const currentBranchName = branchOptions.find((branch) => branch.id === branchId)?.name
  const branchQuery = new URLSearchParams(
    branchId ? { branch: branchId, ...(branchPage > 1 ? { branchPage: String(branchPage) } : {}) } : {},
  ).toString()
  const websocketUrl = process.env.NEXT_PUBLIC_WS_URL

  useEffect(() => {
    if (!branchId || !websocketUrl) {
      setRealtimeStatus("IDLE")
      return
    }
    let invalidateTimer: ReturnType<typeof setTimeout> | undefined
    const connection = createRealtimeConnection({
      branchId,
      websocketUrl,
      issueTicket: (signal) => issueRealtimeTicket(scope.csrf, signal, branchId),
      onStatus: (status) => {
        setRealtimeStatus(status)
        if (status === "CONNECTED") {
          void client.invalidateQueries({ queryKey: ["operations", scope.actor, branchId] })
          void client.invalidateQueries({ queryKey: ["admin", scope.actor, branchId] })
        }
      },
      onEvent: () => {
        if (invalidateTimer) return
        invalidateTimer = setTimeout(() => {
          invalidateTimer = undefined
          void client.invalidateQueries({ queryKey: ["operations", scope.actor, branchId] })
          void client.invalidateQueries({ queryKey: ["admin", scope.actor, branchId] })
        }, 200)
      },
    })
    connection.start()
    return () => {
      if (invalidateTimer) clearTimeout(invalidateTimer)
      connection.stop()
    }
  }, [branchId, client, scope.actor, scope.csrf, websocketUrl])

  const groups = [
    { title: "", links: [{ href: "/overview", label: "Overview" }] },
    {
      title: "Management",
      links: [
        ...(scope.superAdmin ? [{ href: "/branches", label: "Branches" }] : []),
        { href: "/services", label: "Services" },
        { href: "/counters", label: "Counters" },
        { href: "/users", label: "Users" },
        { href: "/displays", label: "Displays" },
      ],
    },
    { title: "Operations", links: [{ href: "/queue", label: "Queue Tickets" }] },
    { title: "Analytics", links: [{ href: "/reports", label: "Reports" }] },
    { title: "Account", links: [{ href: "/profile", label: "Change Password" }] },
  ]
  const active = groups.flatMap(({ links }) => links).find(({ href }) => pathname === href)

  const navigation = (
    <nav aria-label="Administration" className="space-y-5">
      {groups.map(({ title, links }) => (
        <section key={title || "overview"} aria-label={title || undefined}>
          {title && <h2 className="px-3 pb-1 text-xs font-medium text-muted-foreground">{title}</h2>}
          <ul className="grid gap-1">
            {links.map(({ href, label }) => (
              <li key={href}>
                <Link
                  href={branchQuery ? `${href}?${branchQuery}` : href}
                  aria-current={active?.href === href ? "page" : undefined}
                  onClick={() => setMobileOpen(false)}
                  className={cn(
                    "flex min-h-10 items-center rounded-md px-3 text-sm font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
                    active?.href === href && "bg-primary/10 text-primary",
                  )}
                >
                  {label}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </nav>
  )

  const realtimeLabel =
    realtimeStatus === "CONNECTED"
      ? "Live updates connected"
      : realtimeStatus === "AUTH_REQUIRED"
        ? "Sign in required"
        : realtimeStatus === "IDLE"
          ? "Live updates unavailable"
          : realtimeStatus === "DISCONNECTED"
            ? "Offline"
            : "Reconnecting"

  return (
    <header
      data-admin-sidebar="expanded"
      className="sticky top-0 z-20 flex min-h-14 flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-border bg-background px-1 py-2"
    >
      <aside className="fixed inset-y-0 left-0 z-30 hidden h-screen w-56 flex-col overflow-hidden border-r border-border bg-background p-4 text-card-foreground md:flex">
        <Link
          aria-label="QPass overview"
          href={branchQuery ? `/overview?${branchQuery}` : "/overview"}
          className="mb-4 flex min-h-11 shrink-0 items-center gap-3 border-b border-border pb-4 font-semibold"
        >
          <span className="grid size-9 shrink-0 place-items-center rounded-md bg-primary text-primary-foreground" aria-hidden="true">
            Q
          </span>
          <span>
            QPass <span className="block text-xs font-normal text-muted-foreground">Administration</span>
          </span>
        </Link>
        <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">{navigation}</div>
      </aside>

      <div className="flex min-w-0 flex-1 items-center gap-3">
        <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
          <SheetTrigger asChild>
            <Button variant="outline" size="sm" className="md:hidden">Menu</Button>
          </SheetTrigger>
          <SheetContent className="right-auto left-0 max-w-xs border-r border-l-0 md:hidden">
            <SheetTitle className="mb-4 font-semibold">QPass Administration</SheetTitle>
            <SheetDescription className="sr-only">Administration navigation</SheetDescription>
            {navigation}
          </SheetContent>
        </Sheet>

        {scope.superAdmin ? (
          <div className="flex min-w-0 items-center gap-2 sm:gap-3">
            <span className="hidden text-xs font-medium text-muted-foreground sm:inline">Operating branch</span>
            <Select value={branchId ?? ""} onValueChange={(value) => void setBranchParams({ branch: value, page: 1 })}>
              <SelectTrigger className="h-10 w-28 min-w-0 sm:w-56" aria-label="Operating branch">
                <SelectValue placeholder={branches.isPending ? "Loading branches" : "Select a branch"} />
              </SelectTrigger>
              <SelectContent>
                {branchOptions.map((branch) => (
                  <SelectItem key={branch.id} value={branch.id}>{branch.name}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            {branches.isError && <Button variant="outline" size="sm" onClick={() => void branches.refetch()}>Retry</Button>}
            {(branches.data?.pagination.total_pages ?? 1) > 1 && (
              <div className="flex items-center gap-1">
                {branchPage > 1 && (
                  <Button variant="ghost" size="sm" onClick={() => void setBranchParams({ branchPage: branchPage - 1, branch: "", page: 1 })}>
                    Previous page
                  </Button>
                )}
                {branchPage < (branches.data?.pagination.total_pages ?? 0) && (
                  <Button variant="ghost" size="sm" onClick={() => void setBranchParams({ branchPage: branchPage + 1, branch: "", page: 1 })}>
                    Next page
                  </Button>
                )}
              </div>
            )}
          </div>
        ) : (
          <div className="hidden min-w-0 sm:block sm:leading-tight" title={scope.assignedBranch ?? "No branch assigned"}>
            <span className="block text-[11px] text-muted-foreground">Operating branch</span>
            <span className="block max-w-52 truncate text-sm font-medium">
              {currentBranchName ?? (scope.assignedBranch ? "Assigned branch" : "No branch assigned")}
            </span>
          </div>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-2">
        <ConnectionIndicator
          label={realtimeLabel}
          tone={
            realtimeStatus === "CONNECTED"
              ? "positive"
              : realtimeStatus === "AUTH_REQUIRED"
                ? "negative"
                : realtimeStatus === "IDLE"
                  ? "neutral"
                  : "warning"
          }
          compactOnMobile
        />
        <ThemeToggle />
        <SignOutButton onSignOut={signOut.signOut} pending={signOut.pending} error={signOut.error} />
      </div>
    </header>
  )
}
