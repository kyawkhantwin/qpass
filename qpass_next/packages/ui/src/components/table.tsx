import type { ComponentProps } from "react"
import { cn } from "../lib/utils"

export function Table({ className, ...props }: ComponentProps<"table">) {
  return (
    <div className="w-full overflow-auto">
      <table
        {...props}
        data-slot="table"
        className={cn("w-full caption-bottom text-left text-sm", className)}
      />
    </div>
  )
}

export function TableHeader({ className, ...props }: ComponentProps<"thead">) {
  return <thead {...props} data-slot="table-header" className={cn("bg-muted [&_tr]:border-b", className)} />
}

export function TableBody({ className, ...props }: ComponentProps<"tbody">) {
  return <tbody {...props} data-slot="table-body" className={cn("[&_tr:last-child]:border-0", className)} />
}

export function TableRow({ className, ...props }: ComponentProps<"tr">) {
  return (
    <tr
      {...props}
      data-slot="table-row"
      className={cn("border-b border-border transition-colors hover:bg-muted/50", className)}
    />
  )
}

export function TableHead({ className, ...props }: ComponentProps<"th">) {
  return (
    <th
      {...props}
      data-slot="table-head"
      scope="col"
      className={cn("h-11 px-4 text-left align-middle font-medium text-muted-foreground", className)}
    />
  )
}

export function TableCell({ className, ...props }: ComponentProps<"td">) {
  return <td {...props} data-slot="table-cell" className={cn("px-4 py-3 align-middle", className)} />
}
