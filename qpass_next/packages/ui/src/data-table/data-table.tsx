"use client"

import { flexRender, getCoreRowModel, useReactTable, type ColumnDef } from "@tanstack/react-table"
import { Button } from "../components/button"

type Props<Row extends { id: string }> = {
  data: Row[]
  columns: ColumnDef<Row>[]
  page: number
  pageSize: number
  total: number
  onPageChange: (page: number) => void
  loading?: boolean
}

export function DataTable<Row extends { id: string }>({ data, columns, page, pageSize, total, onPageChange, loading }: Props<Row>) {
  const table = useReactTable({
    data, columns, rowCount: total, manualPagination: true,
    getRowId: (row) => row.id,
    getCoreRowModel: getCoreRowModel(),
    state: { pagination: { pageIndex: page - 1, pageSize } },
  })
  return (
    <div className="space-y-3">
      <div className="overflow-x-auto rounded-lg border border-border">
        <table className="w-full text-left text-sm">
          <thead className="bg-muted">
            {table.getHeaderGroups().map((group) => <tr key={group.id}>
              {group.headers.map((header) => <th key={header.id} scope="col" className="px-4 py-3">{header.isPlaceholder ? null : flexRender(header.column.columnDef.header, header.getContext())}</th>)}
            </tr>)}
          </thead>
          <tbody>
            {table.getRowModel().rows.map((row) => <tr key={row.id} className="border-t border-border">
              {row.getVisibleCells().map((cell) => <td key={cell.id} className="px-4 py-3">{flexRender(cell.column.columnDef.cell, cell.getContext())}</td>)}
            </tr>)}
            {!data.length && <tr><td colSpan={columns.length} className="px-4 py-8 text-center text-muted-foreground" role="status">{loading ? "Loading records…" : "No records found."}</td></tr>}
          </tbody>
        </table>
      </div>
      <nav aria-label="Table pagination" className="flex items-center gap-3 text-sm">
        <Button variant="outline" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>Previous</Button>
        <span>Page {page}</span>
        <Button variant="outline" disabled={!table.getCanNextPage()} onClick={() => onPageChange(page + 1)}>Next</Button>
      </nav>
    </div>
  )
}
