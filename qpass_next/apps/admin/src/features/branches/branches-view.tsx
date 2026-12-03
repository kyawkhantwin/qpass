"use client"

import { useState } from "react"
import Link from "next/link"
import { NuqsAdapter } from "nuqs/adapters/next/app"
import { parseAsInteger, useQueryStates } from "nuqs"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from "@tanstack/react-table"
import { useForm } from "react-hook-form"
import { zodResolver } from "@hookform/resolvers/zod"
import { listPaginationSchema } from "@qms/contracts/common/pagination.schema"
import { createBranchSchema, type Branch } from "@qms/contracts/branch/branch.schema"
import { branchesApi } from "@qms/api-client/endpoints/branches"
import { Button } from "@qms/ui/components/button"
import { Input } from "@qms/ui/components/input"

const columns: ColumnDef<Branch>[] = [
  { accessorKey: "name", header: "Branch" },
  { accessorKey: "code", header: "Code" },
  { accessorKey: "timezone", header: "Timezone" },
  { accessorKey: "is_active", header: "Status", cell: ({ row }) => row.original.is_active ? "Active" : "Inactive" },
]

export function BranchesView(props: { scope: string; csrf: string }) {
  return <NuqsAdapter><BranchesTable {...props} /></NuqsAdapter>
}

function BranchesTable({ scope, csrf }: { scope: string; csrf: string }) {
  const client = useQueryClient()
  const [editing, setEditing] = useState<Branch | "new" | null>(null)
  const [filters, setFilters] = useQueryStates({
    page: parseAsInteger.withDefault(1),
    pageSize: parseAsInteger.withDefault(20),
  })
  const { page, pageSize } = listPaginationSchema.parse(filters)
  const key = ["branches", scope]
  const query = useQuery({ queryKey: [...key, page, pageSize], queryFn: ({ signal }) => branchesApi.list(page, pageSize, signal) })
  const status = useMutation({
    mutationFn: (branch: Branch) => branchesApi.setActive(branch.id, !branch.is_active, csrf),
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
  const table = useReactTable({
    data: query.data?.data ?? [],
    columns,
    rowCount: query.data?.pagination.total ?? 0,
    state: { pagination: { pageIndex: page - 1, pageSize } },
    manualPagination: true,
    getRowId: (row) => row.id,
    getCoreRowModel: getCoreRowModel(),
  })
  return (
    <main className="mx-auto max-w-6xl space-y-5 px-6 py-10">
      <Link href="/overview" className="underline">Overview</Link>
      <header className="flex justify-between gap-4"><h1 className="text-3xl font-semibold">Branches</h1><Button onClick={() => setEditing("new")}>Add branch</Button></header>
      {editing && <BranchForm key={editing === "new" ? editing : editing.id} branch={editing} csrf={csrf} onClose={() => setEditing(null)} onSaved={async () => {
        await client.invalidateQueries({ queryKey: key })
        setEditing(null)
      }} />}
      {query.isError && <div role="alert">{query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button></div>}
      {status.isError && <p role="alert">{status.error.message}</p>}
      {query.isPending && <p role="status">Loading branches…</p>}
      {query.isSuccess && (
        <div className="overflow-x-auto rounded-lg border border-border">
          <table className="w-full text-left">
            <thead><tr>{table.getFlatHeaders().map((header) => <th className="p-3" scope="col" key={header.id}>{flexRender(header.column.columnDef.header, header.getContext())}</th>)}<th className="p-3" scope="col">Actions</th></tr></thead>
            <tbody>{table.getRowModel().rows.map((row) => <tr key={row.id} className="border-t border-border">
              {row.getVisibleCells().map((cell) => <td className="p-3" key={cell.id}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</td>)}
              <td className="flex gap-2 p-3">
                <Button variant="outline" onClick={() => setEditing(row.original)}>Edit</Button>
                <Button variant="outline" disabled={status.isPending} onClick={() => {
                  const action = row.original.is_active ? "Deactivate" : "Activate"
                  if (window.confirm(action + " " + row.original.name + "?")) status.mutate(row.original)
                }}>{row.original.is_active ? "Deactivate" : "Activate"}</Button>
              </td>
            </tr>)}</tbody>
          </table>
          {!query.data.data.length && <p className="p-3">No branches found.</p>}
        </div>
      )}
      <nav aria-label="Branch pagination" className="flex items-center gap-3">
        <Button variant="outline" disabled={page <= 1} onClick={() => void setFilters({ page: page - 1 })}>Previous</Button>
        <span>Page {page}</span>
        <Button variant="outline" disabled={!table.getCanNextPage()} onClick={() => void setFilters({ page: page + 1 })}>Next</Button>
      </nav>
    </main>
  )
}

function BranchForm({ branch, csrf, onClose, onSaved }: { branch: Branch | "new"; csrf: string; onClose: () => void; onSaved: () => Promise<void> }) {
  const form = useForm({
    resolver: zodResolver(createBranchSchema),
    defaultValues: branch === "new" ? { code: "", name: "", timezone: "Asia/Yangon" } : {
      code: branch.code, name: branch.name, timezone: branch.timezone,
    },
  })
  const mutation = useMutation({
    mutationFn: (values: ReturnType<typeof createBranchSchema.parse>) => branch === "new" ? branchesApi.create(values, csrf) : branchesApi.update(branch.id, values, csrf),
  })
  return (
    <form className="grid max-w-lg gap-3 rounded-lg border border-border p-5" noValidate onSubmit={form.handleSubmit(async (values) => {
      try {
        await mutation.mutateAsync(values)
        await onSaved()
      } catch (error) {
        form.setError("root", { message: error instanceof Error ? error.message : "Saving failed." })
      }
    })}>
      <h2 className="text-lg font-semibold">{branch === "new" ? "Create branch" : "Edit branch"}</h2>
      {(["name", "code", "timezone"] as const).map((field) => {
        const error = form.formState.errors[field]
        return <label key={field} className="grid gap-1 capitalize">
          {field}
          <Input required aria-invalid={Boolean(error)} aria-describedby={error ? "branch-" + field + "-error" : undefined} {...form.register(field)} />
          {error && <span id={"branch-" + field + "-error"} role="alert">{error.message}</span>}
        </label>
      })}
      {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
      <div className="flex gap-2">
        <Button type="submit" disabled={form.formState.isSubmitting}>{form.formState.isSubmitting ? "Saving…" : "Save branch"}</Button>
        <Button variant="outline" disabled={form.formState.isSubmitting} onClick={() => {
          if (!form.formState.isDirty || window.confirm("Discard unsaved changes?")) onClose()
        }}>Cancel</Button>
      </div>
    </form>
  )
}
