"use client"

import { useState } from "react"
import { parseAsInteger, useQueryState } from "nuqs"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import type { ColumnDef } from "@tanstack/react-table"
import { Controller, useForm } from "react-hook-form"
import { adminApi } from "@qms/api-client/endpoints/admin"
import { ApiError } from "@qms/api-client/core/error"
import type { User } from "@qms/contracts/user/user.schema"
import {
  counterOperatorSchema,
  counterServicesSchema,
  createCounterSchema,
  createServiceSchema,
  createUserSchema,
  updateCounterSchema,
  updateServiceSchema,
  updateUserSchema,
} from "@qms/contracts/branch/management.schema"
import { Button } from "@qms/ui/components/button"
import { Sheet, SheetTitle, SheetDescription, SheetContent } from "@qms/ui/components/sheet"
import { Input } from "@qms/ui/components/input"
import { Badge } from "@qms/ui/components/badge"
import { DataTable } from "@qms/ui/data-table/data-table"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@qms/ui/components/select"
import { ConfirmDialog } from "@qms/ui/patterns/confirm-dialog"
import { MoreActionItem, MoreActions } from "@qms/ui/components/more-actions"
import { toast } from "@qms/ui/components/sonner"
import { BranchScopeView, type BranchScope } from "@/features/branch-scope/branch-scope"

type Resource = "services" | "counters" | "users"
type Row = { id: string } & Record<string, unknown>
type Editor = { row?: Row; assignment?: "services" | "operator" }
type Values = Record<string, string>

async function listBranchUsers(branchId: string, signal: AbortSignal) {
  const users: User[] = []
  let page = 1
  while (true) {
    const result = await adminApi.users.list(branchId, page, signal)
    users.push(...result.data)
    if (page >= result.pagination.total_pages) return users
    page += 1
  }
}

const resources = {
  services: {
    label: "Service",
    fields: ["name", "name_mm", "prefix", "display_order"],
    columns: ["name", "prefix", "display_order"],
    create: createServiceSchema,
    update: updateServiceSchema,
  },
  counters: {
    label: "Counter",
    fields: ["name", "code"],
    columns: ["name", "code", "status"],
    create: createCounterSchema,
    update: updateCounterSchema,
  },
  users: {
    label: "User",
    fields: ["username", "display_name", "role", "password"],
    columns: ["username", "display_name", "role"],
    create: createUserSchema,
    update: updateUserSchema,
  },
} as const
const labels: Record<string, string> = {
  name: "Name",
  name_mm: "Myanmar name",
  prefix: "Ticket prefix",
  display_order: "Display order",
  code: "Code",
  status: "Counter status",
  username: "Username",
  display_name: "Display name",
  role: "Role",
  password: "Password",
  is_active: "Active status",
  service_ids: "Services",
  user_id: "Operator",
}

export function ManagementView({ resource, scope }: { resource: Resource; scope: BranchScope }) {
  return (
    <BranchScopeView scope={scope}>
      {(branchId) => <Records resource={resource} scope={scope} branchId={branchId} />}
    </BranchScopeView>
  )
}

function Records({
  resource,
  scope,
  branchId,
}: {
  resource: Resource
  scope: BranchScope
  branchId: string
}) {
  const client = useQueryClient()
  const [requestedPage, setPage] = useQueryState("page", parseAsInteger.withDefault(1))
  const page = Math.min(1_000_000, Math.max(1, requestedPage))
  const [editor, setEditor] = useState<Editor | null>(null)
  const config = resources[resource]
  const key = ["admin", scope.actor, branchId, resource]
  const operators = useQuery({
    queryKey: ["admin", scope.actor, branchId, "users", "operator-options"],
    enabled: resource === "counters",
    queryFn: ({ signal }) => listBranchUsers(branchId, signal),
  })
  const query = useQuery({
    queryKey: [...key, page],
    queryFn: async ({ signal }): Promise<{ rows: Row[]; total: number }> => {
      const result = await adminApi[resource].list(branchId, page, signal)
      return { rows: result.data, total: result.pagination.total }
    },
  })
  const columns: ColumnDef<Row>[] = [
    ...config.columns.map((field): ColumnDef<Row> => ({
      accessorKey: field,
      header: labels[field],
      cell: ({ row }) => {
        const value = String(row.original[field] ?? "—")
        if (field !== "status") return value
        const statusLabels: Record<string, string> = { OPEN: "Open", CLOSED: "Closed", PAUSED: "Paused" }
        const label = statusLabels[value]
        return (
          <Badge variant={value === "OPEN" ? "completed" : value === "PAUSED" ? "serving" : "secondary"}>
            {label ?? value}
          </Badge>
        )
      },
    })),
    ...(resource === "counters"
      ? [
          {
            id: "operator",
            header: "Assigned operator",
            cell: ({ row }: { row: { original: Row } }) => {
              if (!row.original.user_id) return <span className="text-muted-foreground">Unassigned</span>
              const operator = operators.data?.find((user) => user.id === row.original.user_id)
              if (!operator)
                return (
                  <span className="text-muted-foreground">
                    {operators.isPending ? "Loading…" : "Name unavailable"}
                  </span>
                )
              return (
                <div>
                  <p className="font-medium">{operator.display_name}</p>
                  <p className="text-xs text-muted-foreground">
                    @{operator.username}
                    {operator.is_active ? "" : " · Inactive"}
                  </p>
                </div>
              )
            },
          },
        ]
      : []),
    {
      id: "active",
      header: "Availability",
      cell: ({ row }) => (
        <Badge variant={row.original.is_active ? "default" : "secondary"}>
          {row.original.is_active ? "Active" : "Inactive"}
        </Badge>
      ),
    },
    {
      id: "actions",
      header: "Actions",
      cell: ({ row }) => (
        <MoreActions>
          <MoreActionItem onSelect={() => setEditor({ row: row.original })}>Edit</MoreActionItem>
          {resource === "services" && Boolean(row.original.is_active) && (
            <MoreActionItem onSelect={async () => {
              if (!window.confirm("Start a new batch for this service? Its current batch must have reached 3,000.")) return
              try {
                const result = await adminApi.resetServiceSequence(branchId, row.original.id, scope.csrf)
                toast.success(`Batch ${result.data.sequence_batch} started`)
              } catch (error) {
                toast.error(error instanceof Error ? error.message : "Could not reset the queue number")
              }
            }}>Reset queue number</MoreActionItem>
          )}
          {resource === "counters" && (
            <>
              <MoreActionItem onSelect={() => setEditor({ row: row.original, assignment: "services" })}>
                Services
              </MoreActionItem>
              <MoreActionItem onSelect={() => setEditor({ row: row.original, assignment: "operator" })}>
                {row.original.user_id ? "Change operator" : "Assign operator"}
              </MoreActionItem>
            </>
          )}
        </MoreActions>
      ),
    },
  ]
  const pageTitle = resource === "services" ? "Services" : resource === "counters" ? "Counters" : "Users"
  return (
    <>
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div className="grid gap-1">
          <h1 className="text-[1.625rem] font-semibold tracking-tight">{pageTitle}</h1>
          <p className="text-sm text-muted-foreground">Manage {pageTitle.toLowerCase()} for this branch.</p>
        </div>
        <Button onClick={() => setEditor({})}>Add {config.label.toLowerCase()}</Button>
      </header>
      {editor && (
        <EditorForm
          key={(editor.row?.id ?? "new") + (editor.assignment ?? "")}
          resource={resource}
          editor={editor}
          scope={scope}
          branchId={branchId}
          close={() => setEditor(null)}
          saved={async () => {
            await client.invalidateQueries({ queryKey: key })
            toast.success(`${config.label} changes saved`)
            setEditor(null)
          }}
        />
      )}
      {query.isError ? (
        <div role="alert">
          {query.error.message} <Button onClick={() => void query.refetch()}>Retry</Button>
        </div>
      ) : (
        <DataTable
          data={query.data?.rows ?? []}
          columns={columns}
          page={page}
          total={query.data?.total ?? 0}
          pageSize={20}
          onPageChange={(value) => void setPage(value)}
          loading={query.isPending}
        />
      )}
    </>
  )
}

function EditorForm({
  resource,
  editor,
  scope,
  branchId,
  close,
  saved,
}: {
  resource: Resource
  editor: Editor
  scope: BranchScope
  branchId: string
  close: () => void
  saved: () => Promise<void>
}) {
  const { row, assignment } = editor
  const operators = useQuery({
    queryKey: ["admin", scope.actor, branchId, "users", "operator-options"],
    enabled: assignment === "operator",
    queryFn: ({ signal }) => listBranchUsers(branchId, signal),
    select: (users) => users.filter((user) => user.role === "OPERATOR" && user.is_active),
  })
  const [discardOpen, setDiscardOpen] = useState(false)
  const config = resources[resource]
  const normalFields = config.fields.filter((field) => !row || field !== "username")
  const fields =
    assignment === "services"
      ? ["service_ids"]
      : assignment === "operator"
        ? ["user_id"]
        : row
          ? [...normalFields, "is_active"]
          : normalFields
  const closeEditor = () => {
    if (form.formState.isSubmitting) return
    if (form.formState.isDirty) setDiscardOpen(true)
    else close()
  }
  const form = useForm<Values>({
    defaultValues: Object.fromEntries(
      fields.map((field) => [
        field,
        field === "password"
          ? ""
          : String(row?.[field] ?? (field === "role" ? "OPERATOR" : field === "display_order" ? "0" : "")),
      ]),
    ),
  })
  const mutation = useMutation({
    gcTime: 0,
    mutationFn: async (values: Values) => {
      if (assignment && row) {
        const parsed =
          assignment === "services"
            ? counterServicesSchema.parse({
                service_ids: (values.service_ids ?? "")
                  .split(",")
                  .map((value) => value.trim())
                  .filter(Boolean),
              })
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
          form.setError(typeof field === "string" && fields.includes(field) ? field : "root", {
            message: issue.message,
          })
        }
        return false
      }
      await adminApi[resource].save(branchId, row?.id, parsed.data, scope.csrf)
      return true
    },
  })
  return (
    <>
      <Sheet
        open
        onOpenChange={(open) => {
          if (!open) closeEditor()
        }}
      >
        <SheetContent>
          <SheetTitle className="text-lg font-semibold">
            {assignment
              ? labels[assignment === "services" ? "service_ids" : "user_id"] + " assignment"
              : (row ? "Edit " : "Add ") + config.label.toLowerCase()}
          </SheetTitle>
          <SheetDescription className="mb-5 mt-1 text-sm text-muted-foreground">
            Changes apply to the selected operating branch.
          </SheetDescription>
          <form
            className="grid max-w-lg gap-3"
            noValidate
            onSubmit={form.handleSubmit(async (values) => {
              try {
                if ((await mutation.mutateAsync(values)) !== false) await saved()
              } catch (error) {
                const details = error instanceof ApiError ? error.details : undefined
                for (const detail of details ?? [])
                  if (fields.includes(detail.field)) form.setError(detail.field, { message: detail.message })
                form.setError("root", { message: error instanceof Error ? error.message : "Unable to save." })
              } finally {
                mutation.reset()
              }
            })}
          >
            {fields.map((field) => {
              const message = form.formState.errors[field]?.message
              const choices =
                field === "role"
                  ? scope.superAdmin
                    ? ["OPERATOR", "ADMIN", "SUPER_ADMIN"]
                    : ["OPERATOR"]
                  : field === "is_active"
                    ? ["true", "false"]
                    : null
              return (
                <label className="grid gap-1" key={field}>
                  {labels[field]}
                  {field === "password" && row ? " (leave empty to keep current password)" : ""}
                  {field === "user_id" ? (
                    <Controller
                      control={form.control}
                      name="user_id"
                      render={({ field: control }) => (
                        <Select
                          value={control.value || "unassigned"}
                          onValueChange={(value) => control.onChange(value === "unassigned" ? "" : value)}
                          disabled={!operators.isSuccess || form.formState.isSubmitting}
                        >
                          <SelectTrigger aria-label="Operator">
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="unassigned">Unassigned</SelectItem>
                            {control.value && !operators.data?.some((user) => user.id === control.value) && (
                              <SelectItem value={control.value}>Current assignment</SelectItem>
                            )}
                            {operators.data?.map((user) => (
                              <SelectItem key={user.id} value={user.id}>
                                {user.display_name} (@{user.username})
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      )}
                    />
                  ) : choices ? (
                    <Controller
                      control={form.control}
                      name={field as keyof Values}
                      render={({ field: control }) => (
                        <Select
                          value={control.value}
                          onValueChange={control.onChange}
                          disabled={form.formState.isSubmitting}
                        >
                          <SelectTrigger aria-invalid={Boolean(message)}>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            {choices.map((choice) => (
                              <SelectItem key={choice} value={choice}>
                                {field === "is_active" ? (choice === "true" ? "Active" : "Inactive") : choice}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      )}
                    />
                  ) : (
                    <Input
                      type={field === "password" ? "password" : field === "display_order" ? "number" : "text"}
                      autoComplete={field === "password" ? "new-password" : undefined}
                      placeholder={
                        field === "service_ids"
                          ? "Service IDs separated by commas"
                          : field === "user_id"
                            ? "Operator ID, or blank to unassign"
                            : undefined
                      }
                      aria-invalid={Boolean(message)}
                      aria-describedby={message ? "management-" + field + "-error" : undefined}
                      {...form.register(field)}
                    />
                  )}
                  {message && (
                    <span id={"management-" + field + "-error"} role="alert">
                      {message}
                    </span>
                  )}
                </label>
              )
            })}
            {form.formState.errors.root && <p role="alert">{form.formState.errors.root.message}</p>}
            <div className="sticky bottom-0 flex flex-wrap justify-start gap-2 border-t border-border bg-popover pt-3">
              <Button type="submit" loading={form.formState.isSubmitting}>
                {form.formState.isSubmitting ? "Saving…" : "Save"}
              </Button>
              <Button variant="outline" disabled={form.formState.isSubmitting} onClick={closeEditor}>
                Cancel
              </Button>
            </div>
          </form>
        </SheetContent>
      </Sheet>
      <ConfirmDialog
        open={discardOpen}
        onOpenChange={setDiscardOpen}
        title="Discard your changes?"
        description="The unsaved management changes will be lost."
        destructive
        confirmLabel="Discard changes"
        onConfirm={close}
      />
    </>
  )
}
