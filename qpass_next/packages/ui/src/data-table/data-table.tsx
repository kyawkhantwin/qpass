"use client"

import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from "@tanstack/react-table"
import { Button } from "../components/button"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/table"

type Props<Row extends { id: string }> = {
  data: Row[]
  columns: ColumnDef<Row>[]
  page: number
  pageSize: number
  total: number
  onPageChange: (page: number) => void
  loading?: boolean
}

export function DataTable<Row extends { id: string }>({
  data,
  columns,
  page,
  pageSize,
  total,
  onPageChange,
  loading,
}: Props<Row>) {
  const table = useReactTable({
    data,
    columns,
    rowCount: total,
    manualPagination: true,
    getRowId: (row) => row.id,
    getCoreRowModel: getCoreRowModel(),
    state: { pagination: { pageIndex: page - 1, pageSize } },
  })
  return (
    <div className="space-y-3">
      <div className="rounded-xl border border-border bg-card">
        <Table>
          <TableHeader>
            {table.getHeaderGroups().map((group) => (
              <TableRow key={group.id}>
                {group.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    className={header.column.id === "actions" ? "text-right" : undefined}
                  >
                    {header.isPlaceholder
                      ? null
                      : flexRender(header.column.columnDef.header, header.getContext())}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {loading
              ? Array.from({ length: 5 }, (_, rowIndex) => (
                  <TableRow key={`skeleton-${rowIndex}`} aria-hidden="true">
                    {columns.map((column, columnIndex) => (
                      <TableCell key={`skeleton-${rowIndex}-${columnIndex}`}>
                        <span className="block h-3 w-2/3 animate-pulse rounded bg-muted motion-reduce:animate-none" />
                      </TableCell>
                    ))}
                  </TableRow>
                ))
              : table.getRowModel().rows.map((row) => (
                  <TableRow key={row.id}>
                    {row.getVisibleCells().map((cell) => (
                  <TableCell
                    key={cell.id}
                    className={cell.column.id === "actions" ? "text-right [&>div]:justify-end" : undefined}
                  >
                    {flexRender(cell.column.columnDef.cell, cell.getContext())}
                  </TableCell>
                    ))}
                  </TableRow>
                ))}
            {!loading && !data.length && (
              <TableRow>
                <TableCell
                  colSpan={columns.length}
                  className="py-8 text-left text-muted-foreground"
                  role="status"
                >
                  {loading ? "Loading records…" : "No records found."}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      <nav aria-label="Table pagination" className="flex items-center gap-3 text-sm">
        <Button variant="outline" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>
          Previous
        </Button>
        <span>Page {page}</span>
        <Button variant="outline" disabled={!table.getCanNextPage()} onClick={() => onPageChange(page + 1)}>
          Next
        </Button>
      </nav>
    </div>
  )
}
