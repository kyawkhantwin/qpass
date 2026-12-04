"use client"

import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { parseAsInteger, parseAsString, useQueryStates } from "nuqs"
import { NuqsAdapter } from "nuqs/adapters/next/app"
import { branchesApi } from "@qms/api-client/endpoints/branches"
import { Button } from "@qms/ui/components/button"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@qms/ui/components/select"

export type BranchScope = { actor: string; assignedBranch?: string; superAdmin: boolean; csrf: string }

export function BranchScopeView({
  scope,
  children,
}: {
  scope: BranchScope
  children: (branchId: string) => ReactNode
}) {
  return (
    <NuqsAdapter>
      <BranchPicker scope={scope}>{children}</BranchPicker>
    </NuqsAdapter>
  )
}

function BranchPicker({
  scope,
  children,
}: {
  scope: BranchScope
  children: (branchId: string) => ReactNode
}) {
  const [params, setParams] = useQueryStates({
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

  return (
    <>
      {scope.superAdmin && (
        <div className="flex flex-wrap items-end gap-2">
          <label className="grid gap-1 text-sm font-medium">
            Operating branch
            <Select
              value={branchId ?? ""}
              onValueChange={(value) => void setParams({ branch: value, page: 1 })}
            >
              <SelectTrigger className="min-w-64">
                <SelectValue placeholder="Select a branch" />
              </SelectTrigger>
              <SelectContent>
                {options.map((branch) => (
                  <SelectItem key={branch.id} value={branch.id}>
                    {branch.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </label>
          {branchPage > 1 && (
            <Button
              variant="outline"
              onClick={() => void setParams({ branchPage: branchPage - 1, branch: "", page: 1 })}
            >
              Previous branches
            </Button>
          )}
          {branchPage < (branches.data?.pagination.total_pages ?? 0) && (
            <Button
              variant="outline"
              onClick={() => void setParams({ branchPage: branchPage + 1, branch: "", page: 1 })}
            >
              More branches
            </Button>
          )}
          {branches.isPending && <p role="status">Loading branches…</p>}
          {branches.isError && <Button onClick={() => void branches.refetch()}>Retry branches</Button>}
        </div>
      )}
      {branchId ? (
        <div key={branchId} className="space-y-5">
          {children(branchId)}
        </div>
      ) : (
        <p>Choose an available branch to continue.</p>
      )}
    </>
  )
}
