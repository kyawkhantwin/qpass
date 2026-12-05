"use client"

import { useState } from "react"
import { parseAsInteger, useQueryStates } from "nuqs"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import type { ColumnDef } from "@tanstack/react-table"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { listPaginationSchema } from "@qms/contracts/common/pagination.schema"
import { createBranchSchema, type Branch } from "@qms/contracts/branch/branch.schema"
import { branchesApi } from "@qms/api-client/endpoints/branches"
import { Button } from "@qms/ui/components/button"
import { Input } from "@qms/ui/components/input"
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@qms/ui/components/sheet"
import { DataTable } from "@qms/ui/data-table/data-table"
import { ConfirmDialog } from "@qms/ui/patterns/confirm-dialog"
import { MoreActionItem, MoreActions } from "@qms/ui/components/more-actions"
import { toast } from "@qms/ui/components/sonner"

const columns: ColumnDef<Branch>[] = [
  { accessorKey: "name", header: "Branch" },
  { accessorKey: "code", header: "Code" },
  { accessorKey: "timezone", header: "Timezone" },
  {
    accessorKey: "is_active",
    header: "Status",
    cell: ({ row }) => (row.original.is_active ? "Active" : "Inactive"),
  },
]

export function BranchesView(props: { scope: string; csrf: string }) {
  return <BranchesTable {...props} />
}

function BranchesTable({ scope, csrf }: { scope: string; csrf: string }) {
  const client = useQueryClient()
  const [editing, setEditing] = useState<Branch | "new" | null>(null)
  const [branchToToggle, setBranchToToggle] = useState<Branch | null>(null)
  const [filters, setFilters] = useQueryStates({
    page: parseAsInteger.withDefault(1),
    pageSize: parseAsInteger.withDefault(20),
  })
  const { page, pageSize } = listPaginationSchema.parse(filters)
  const key = ["branches", scope]
  const query = useQuery({
    queryKey: [...key, page, pageSize],
    queryFn: ({ signal }) => branchesApi.list(page, pageSize, signal),
  })
  const status = useMutation({
    mutationFn: (branch: Branch) => branchesApi.setActive(branch.id, !branch.is_active, csrf),
    onSuccess: (_, branch) => {
      toast.success(`${branch.name} ${branch.is_active ? "deactivated" : "activated"}`)
      setBranchToToggle(null)
    },
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
  const tableColumns: ColumnDef<Branch>[] = [
    ...columns,
    {
      id: "actions",
      header: "Actions",
      cell: ({ row }) => (
        <MoreActions
          destructive={row.original.is_active ? (
            <MoreActionItem destructive disabled={status.isPending} onSelect={() => setBranchToToggle(row.original)}>
              Deactivate branch
            </MoreActionItem>
          ) : undefined}
        >
          <MoreActionItem onSelect={() => setEditing(row.original)}>Edit</MoreActionItem>
          {!row.original.is_active && (
            <MoreActionItem disabled={status.isPending} onSelect={() => setBranchToToggle(row.original)}>
              Activate branch
            </MoreActionItem>
          )}
        </MoreActions>
      ),
    },
  ]
  return (
    <section className="space-y-5">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-3xl font-semibold">Branches</h1>
        <Button onClick={() => setEditing("new")}>Add branch</Button>
      </header>
      {editing && (
        <BranchForm
          key={editing === "new" ? editing : editing.id}
          branch={editing}
          csrf={csrf}
          onClose={() => setEditing(null)}
          onSaved={async () => {
            await client.invalidateQueries({ queryKey: key })
            setEditing(null)
          }}
        />
      )}
      <ConfirmDialog
        open={Boolean(branchToToggle)}
        onOpenChange={(open) => {
          if (!open && !status.isPending) setBranchToToggle(null)
        }}
        title={`${branchToToggle?.is_active ? "Deactivate" : "Activate"} branch?`}
        description={`${branchToToggle?.name ?? "This branch"} will ${branchToToggle?.is_active ? "stop being available" : "become available"} to queue operations.`}
        confirmLabel={branchToToggle?.is_active ? "Deactivate branch" : "Activate branch"}
        destructive={Boolean(branchToToggle?.is_active)}
        busy={status.isPending}
        onConfirm={() => {
          if (branchToToggle) status.mutate(branchToToggle)
        }}
      >
        {status.isError && <p role="alert" className="text-sm text-destructive">{status.error.message}</p>}
      </ConfirmDialog>
      {query.isError ? (
        <div role="alert">
          {query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button>
        </div>
      ) : (
        <DataTable
          data={query.data?.data ?? []}
          columns={tableColumns}
          page={page}
          pageSize={pageSize}
          total={query.data?.pagination.total ?? 0}
          onPageChange={(value) => void setFilters({ page: value })}
          loading={query.isPending}
        />
      )}
    </section>
  )
}

function BranchForm({
  branch,
  csrf,
  onClose,
  onSaved,
}: {
  branch: Branch | "new"
  csrf: string
  onClose: () => void
  onSaved: () => Promise<void>
}) {
  const [discardOpen, setDiscardOpen] = useState(false)
  const form = useForm({
    resolver: zodResolver(createBranchSchema),
    defaultValues:
      branch === "new"
        ? { code: "", name: "", timezone: "Asia/Yangon" }
        : {
            code: branch.code,
            name: branch.name,
            timezone: branch.timezone,
          },
  })
  const mutation = useMutation({
    mutationFn: (values: ReturnType<typeof createBranchSchema.parse>) =>
      branch === "new" ? branchesApi.create(values, csrf) : branchesApi.update(branch.id, values, csrf),
  })
  return (
    <>
      <Sheet
        open
        onOpenChange={(open) => {
          if (open || form.formState.isSubmitting) return
          if (form.formState.isDirty) setDiscardOpen(true)
          else onClose()
        }}
      >
        <SheetContent>
          <SheetTitle className="text-lg font-semibold">
            {branch === "new" ? "Create branch" : "Edit branch"}
          </SheetTitle>
          <SheetDescription className="mb-4 mt-1 text-sm text-muted-foreground">
            {branch === "new" ? "Add an operating location." : "Update the branch details."}
          </SheetDescription>
          <form
            className="grid gap-4"
            noValidate
            onSubmit={form.handleSubmit(async (values) => {
              try {
                await mutation.mutateAsync(values)
                toast.success(branch === "new" ? "Branch created" : "Branch updated")
                await onSaved()
              } catch (error) {
                form.setError("root", { message: error instanceof Error ? error.message : "Saving failed." })
              }
            })}
          >
            {(["name", "code", "timezone"] as const).map((field) => {
              const error = form.formState.errors[field]
              return (
                <label key={field} className="grid gap-1 capitalize">
                  {field}
                  <Input
                    required
                    aria-invalid={Boolean(error)}
                    aria-describedby={error ? "branch-" + field + "-error" : undefined}
                    {...form.register(field)}
                  />
                  {error && (
                    <span id={"branch-" + field + "-error"} role="alert">
                      {error.message}
                    </span>
                  )}
                </label>
              )
            })}
            {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
            <div className="sticky bottom-0 flex flex-wrap justify-start gap-2 border-t border-border bg-popover pt-3">
              <Button type="submit" loading={form.formState.isSubmitting}>
                {form.formState.isSubmitting ? "Saving…" : "Save branch"}
              </Button>
              <Button
                variant="outline"
                disabled={form.formState.isSubmitting}
                onClick={() => {
                  if (form.formState.isDirty) setDiscardOpen(true)
                  else onClose()
                }}
              >
                Cancel
              </Button>
            </div>
          </form>
        </SheetContent>
      </Sheet>
      <ConfirmDialog
        open={discardOpen}
        onOpenChange={setDiscardOpen}
        title="Discard branch changes?"
        description="Your unsaved branch changes will be lost."
        destructive
        confirmLabel="Discard changes"
        onConfirm={onClose}
      />
    </>
  )
}
