"use client"

import { useState } from "react"
import { parseAsInteger, useQueryState } from "nuqs"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import type { ColumnDef } from "@tanstack/react-table"
import { useForm } from "react-hook-form"
import { adminApi } from "@qms/api-client/endpoints/admin"
import { ApiError } from "@qms/api-client/core/error"
import { counterOperatorSchema, counterServicesSchema, createCounterSchema, createServiceSchema, createUserSchema, updateCounterSchema, updateServiceSchema, updateUserSchema } from "@qms/contracts/branch/management.schema"
import { Button } from "@qms/ui/components/button"
import { Sheet, SheetTitle, SheetDescription, SheetContent } from "@qms/ui/components/sheet"
import { Input } from "@qms/ui/components/input"
import { Badge } from "@qms/ui/components/badge"
import { DataTable } from "@qms/ui/data-table/data-table"
import { BranchScopeView, type BranchScope } from "@/features/branch-scope/branch-scope"

type Resource = "services" | "counters" | "users"
type Row = { id: string } & Record<string, unknown>
type Editor = { row?: Row; assignment?: "services" | "operator" }
type Values = Record<string, string>

const resources = {
  services: { label: "Service", fields: ["name", "name_mm", "prefix", "display_order"], columns: ["name", "prefix", "display_order"], create: createServiceSchema, update: updateServiceSchema },
  counters: { label: "Counter", fields: ["name", "code"], columns: ["name", "code", "status"], create: createCounterSchema, update: updateCounterSchema },
  users: { label: "User", fields: ["username", "display_name", "role", "password"], columns: ["username", "display_name", "role"], create: createUserSchema, update: updateUserSchema },
} as const
const labels: Record<string, string> = {
  name: "Name", name_mm: "Myanmar name", prefix: "Ticket prefix", display_order: "Display order",
  code: "Code", status: "Counter status", username: "Username", display_name: "Display name",
  role: "Role", password: "Password", is_active: "Active status", service_ids: "Services", user_id: "Operator",
}

export function ManagementView({ resource, scope }: { resource: Resource; scope: BranchScope }) {
  return <BranchScopeView scope={scope}>{(branchId) => <Records resource={resource} scope={scope} branchId={branchId} />}</BranchScopeView>
}

function Records({ resource, scope, branchId }: { resource: Resource; scope: BranchScope; branchId: string }) {
  const client = useQueryClient()
  const [requestedPage, setPage] = useQueryState("page", parseAsInteger.withDefault(1))
  const page = Math.min(1_000_000, Math.max(1, requestedPage))
  const [editor, setEditor] = useState<Editor | null>(null)
  const config = resources[resource]
  const key = ["admin", scope.actor, branchId, resource]
  const query = useQuery({
    queryKey: [...key, page],
    queryFn: async ({ signal }): Promise<{ rows: Row[]; total: number }> => {
      const result = await adminApi[resource].list(branchId, page, signal)
      return { rows: result.data, total: result.pagination.total }
    },
  })
  const columns: ColumnDef<Row>[] = [
    ...config.columns.map((field): ColumnDef<Row> => ({
      accessorKey: field, header: labels[field], cell: ({ row }) => String(row.original[field] ?? "—"),
    })),
    { id: "active", header: "Status", cell: ({ row }) => <Badge variant={row.original.is_active ? "default" : "secondary"}>{row.original.is_active ? "Active" : "Inactive"}</Badge> },
    { id: "actions", header: "Actions", cell: ({ row }) => <div className="flex flex-wrap gap-2">
      <Button variant="outline" onClick={() => setEditor({ row: row.original })}>Edit</Button>
      {resource === "counters" && <>
        <Button variant="outline" onClick={() => setEditor({ row: row.original, assignment: "services" })}>Services</Button>
        <Button variant="outline" onClick={() => setEditor({ row: row.original, assignment: "operator" })}>Operator</Button>
      </>}
    </div> },
  ]
  return <>
    <Button onClick={() => setEditor({})}>Add {config.label.toLowerCase()}</Button>
    {editor && <EditorForm key={(editor.row?.id ?? "new") + (editor.assignment ?? "")} resource={resource} editor={editor} scope={scope} branchId={branchId} close={() => setEditor(null)} saved={async () => {
      await client.invalidateQueries({ queryKey: key })
      setEditor(null)
    }} />}
    {query.isError ? <div role="alert">{query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button></div> : <DataTable data={query.data?.rows ?? []} columns={columns} page={page} total={query.data?.total ?? 0} pageSize={20} onPageChange={(value) => void setPage(value)} loading={query.isPending} />}
  </>
}

function EditorForm({ resource, editor, scope, branchId, close, saved }: {
  resource: Resource; editor: Editor; scope: BranchScope; branchId: string; close: () => void; saved: () => Promise<void>
}) {
  const { row, assignment } = editor
  const config = resources[resource]
  const normalFields = config.fields.filter((field) => !row || field !== "username")
  const fields = assignment === "services" ? ["service_ids"] : assignment === "operator" ? ["user_id"] : row ? [...normalFields, "is_active"] : normalFields
  const closeEditor = () => {
    if (form.formState.isSubmitting) return
    if (!form.formState.isDirty || window.confirm("Discard changes?")) close()
  }
  const form = useForm<Values>({
    defaultValues: Object.fromEntries(fields.map((field) => [
      field, field === "password" ? "" : String(row?.[field] ?? (field === "role" ? "OPERATOR" : field === "display_order" ? "0" : "")),
    ])),
  })
  const mutation = useMutation({
    gcTime: 0,
    mutationFn: async (values: Values) => {
      if (assignment && row) {
        const parsed = assignment === "services"
          ? counterServicesSchema.parse({ service_ids: (values.service_ids ?? "").split(",").map((value) => value.trim()).filter(Boolean) })
          : counterOperatorSchema.parse({ user_id: values.user_id?.trim() || null })
        await adminApi.assignCounter(branchId, row.id, assignment, parsed, scope.csrf)
        return
      }
      const payload: Record<string, unknown> = { ...values }
      if (resource === "users") {
        payload.branch_id = values.role === "SUPER_ADMIN" ? null : branchId
        if (row && !values.password) delete payload.password
      } else if (!row) {
        payload.branch_id = branchId
      }
      if (resource === "services") payload.display_order = Number(values.display_order)
      if (row) payload.is_active = values.is_active === "true"
      const parsed = (row ? config.update : config.create).safeParse(payload)
      if (!parsed.success) {
        for (const issue of parsed.error.issues) {
          const field = issue.path[0]
          form.setError(typeof field === "string" && fields.includes(field) ? field : "root", { message: issue.message })
        }
        return false
      }
      await adminApi[resource].save(branchId, row?.id, parsed.data, scope.csrf)
      return true
    },
  })
  return <Sheet open onOpenChange={(open) => { if (!open) closeEditor() }}>
    <SheetContent>
      <SheetTitle className="text-xl font-semibold">{assignment ? labels[assignment === "services" ? "service_ids" : "user_id"] + " assignment" : (row ? "Edit " : "Add ") + config.label.toLowerCase()}</SheetTitle>
      <SheetDescription className="mb-5 mt-1 text-sm text-muted-foreground">Changes apply to the selected operating branch.</SheetDescription>
      <form className="grid max-w-lg gap-3" noValidate onSubmit={form.handleSubmit(async (values) => {
        try {
          if (await mutation.mutateAsync(values) !== false) await saved()
        } catch (error) {
          const details = error instanceof ApiError ? error.details : undefined
          for (const detail of details ?? []) if (fields.includes(detail.field)) form.setError(detail.field, { message: detail.message })
          form.setError("root", { message: error instanceof Error ? error.message : "Unable to save." })
        } finally {
          mutation.reset()
        }
      })}>
        {fields.map((field) => {
          const message = form.formState.errors[field]?.message
          const choices = field === "role" ? (scope.superAdmin ? ["OPERATOR", "ADMIN", "SUPER_ADMIN"] : ["OPERATOR"]) : field === "is_active" ? ["true", "false"] : null
          return <label className="grid gap-1" key={field}>
            {labels[field]}{field === "password" && row ? " (leave empty to keep current password)" : ""}
            {choices ? <select className="rounded-md border border-border px-3 py-2" {...form.register(field)}>{choices.map((choice) => <option key={choice}>{choice}</option>)}</select> : <Input
              type={field === "password" ? "password" : field === "display_order" ? "number" : "text"}
              autoComplete={field === "password" ? "new-password" : undefined}
              placeholder={field === "service_ids" ? "Service IDs separated by commas" : field === "user_id" ? "Operator ID, or blank to unassign" : undefined}
              aria-invalid={Boolean(message)} aria-describedby={message ? "management-" + field + "-error" : undefined} {...form.register(field)}
            />}
            {message && <span id={"management-" + field + "-error"} role="alert">{message}</span>}
          </label>
        })}
        {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
        <div className="flex gap-2">
          <Button type="submit" disabled={form.formState.isSubmitting}>{form.formState.isSubmitting ? "Saving…" : "Save"}</Button>
          <Button variant="outline" disabled={form.formState.isSubmitting} onClick={closeEditor}>Cancel</Button>
        </div>
      </form>
    </SheetContent>
  </Sheet>
}
