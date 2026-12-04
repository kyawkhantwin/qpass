"use client"

import Link from "next/link"
import { usePathname } from "next/navigation"
import { useState } from "react"
import { Button } from "@qms/ui/components/button"
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@qms/ui/components/sheet"
import { SignOutButton } from "@qms/ui/components/sign-out-button"
import { useSignOut } from "@qms/auth/client/use-sign-out"
import { ThemeToggle } from "@qms/ui/components/theme-toggle"
import { cn } from "@qms/ui/lib/utils"
import type { BranchScope } from "@/features/branch-scope/branch-scope"

export function AdminNav({ scope }: { scope: BranchScope }) {
  const pathname = usePathname()
  const signOut = useSignOut(scope.csrf)
  const [collapsed, setCollapsed] = useState(false)
  const [mobileOpen, setMobileOpen] = useState(false)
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
    <nav aria-label="Administration" className="space-y-4">
      {groups.map(({ title, links }) => (
        <div key={title}>
          {title && <p className="px-3 pb-1 text-xs font-medium text-muted-foreground">{title}</p>}
          <ul className="grid gap-1">
            {links.map(({ href, label }) => (
              <li key={href}>
                <Link
                  href={href}
                  aria-current={active?.href === href ? "page" : undefined}
                  onClick={() => setMobileOpen(false)}
                  className={cn(
                    "flex min-h-10 items-center rounded-md px-3 text-sm font-medium hover:bg-muted",
                    active?.href === href && "bg-primary/10 text-primary",
                  )}
                >
                  {label}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  )

  return (
    <header
      data-admin-sidebar={collapsed ? "collapsed" : "expanded"}
      className="flex min-h-16 flex-wrap items-center justify-between gap-2 border-b border-border"
    >
      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-30 hidden overflow-y-auto border-r border-border bg-sidebar p-3 text-card-foreground lg:block",
          collapsed ? "w-16" : "w-60",
        )}
      >
        <Link
          aria-label="QMS overview"
          href="/overview"
          className="mb-5 flex min-h-10 items-center gap-2 font-semibold"
        >
          <span
            className="grid size-9 shrink-0 place-items-center rounded-lg bg-primary text-primary-foreground"
            aria-hidden="true"
          >
            Q
          </span>
          {!collapsed && (
            <span>
              QPass <span className="block text-xs font-normal text-muted-foreground">Administration</span>
            </span>
          )}
        </Link>
        {!collapsed && navigation}
      </aside>
      <div className="flex items-center gap-3">
        <Button
          variant="outline"
          size="sm"
          className="hidden lg:inline-flex"
          aria-expanded={!collapsed}
          onClick={() => setCollapsed(!collapsed)}
        >
          {collapsed ? "Show sidebar" : "Hide sidebar"}
        </Button>
        <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
          <SheetTrigger asChild>
            <Button variant="outline" size="sm" className="lg:hidden">
              Menu
            </Button>
          </SheetTrigger>
          <SheetContent className="right-auto left-0 max-w-xs border-r border-l-0">
            <SheetTitle className="mb-4 font-semibold">QMS Administration</SheetTitle>
            <SheetDescription className="sr-only">Administration navigation</SheetDescription>
            {navigation}
          </SheetContent>
        </Sheet>
        <span className="text-sm text-muted-foreground">
          Administration <span aria-hidden="true">/</span> {active?.label}
        </span>
      </div>
      <div className="flex items-center gap-2">
        <ThemeToggle />
        <SignOutButton onSignOut={signOut.signOut} pending={signOut.pending} error={signOut.error} />
      </div>
    </header>
  )
}
