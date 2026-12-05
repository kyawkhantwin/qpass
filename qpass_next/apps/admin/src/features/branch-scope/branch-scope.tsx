"use client"

import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { parseAsInteger, parseAsString, useQueryStates } from "nuqs"
import { branchesApi } from "@qms/api-client/endpoints/branches"

export type BranchScope = { actor: string; assignedBranch?: string; superAdmin: boolean; csrf: string }

export function BranchScopeView({
  scope,
  children,
}: {
  scope: BranchScope
  children: (branchId: string) => ReactNode
}) {
  return <BranchPicker scope={scope}>{children}</BranchPicker>
}

function BranchPicker({
  scope,
  children,
}: {
  scope: BranchScope
  children: (branchId: string) => ReactNode
}) {
  const [params] = useQueryStates({
    branch: parseAsString.withDefault(""),
    branchPage: parseAsInteger.withDefault(1),
    page: parseAsInteger.withDefault(1),
  })
  const branchPage = Math.min(1_000_000, Math.max(1, params.branchPage))
  const branches = useQuery({
    queryKey: ["branch-picker", scope.actor, branchPage],
    queryFn: ({ signal }) => branchesApi.list(branchPage, 100, signal),
    enabled: scope.superAdmin,
  })
  const options = branches.data?.data ?? []
  const branchId = scope.superAdmin
    ? params.branch
      ? options.find((item) => item.id === params.branch)?.id
      : options[0]?.id
    : scope.assignedBranch

  if (scope.superAdmin && branches.isPending) return <p role="status">Loading the selected branch…</p>
  if (branches.isError && scope.superAdmin) return <p role="alert">Branch selection is unavailable. Use the navigation bar to retry.</p>
  if (!branchId) return <p role="status">Choose an available branch from the navigation bar to continue.</p>
  return <div key={branchId} className="space-y-5">{children(branchId)}</div>
}
