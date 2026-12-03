# QMS web

This pnpm workspace contains the Admin, Cashier and Display Next.js applications. The Go backend and Kotlin kiosk are sibling projects.

| Application | Workspace | Local port |
| --- | --- | --- |
| Admin | `apps/admin` | 3000 |
| Cashier | `apps/cashier` | 3001 |
| Display | `apps/display` | 3002 |

## Development

From this directory, use Node.js 22 or 24 and pnpm 10.15.0. Run `pnpm install` to resolve the workspace dependencies and refresh the root lockfile. Run `pnpm dev` for all apps, or use `pnpm dev:admin`, `pnpm dev:cashier` or `pnpm dev:display` individually.

The Admin Portal includes branch, service, counter and user configuration, queue history and basic reporting. The Cashier Portal uses the Go counter commands and reconciles after WebSocket notifications. The TV accepts a protected installer code and reads branch-scoped Go snapshots and notifications. All three consume the shadcn-style primitives in `packages/ui`, including the shared Radix Sheet. Full build and browser integration verification require a refreshed lockfile and installed dependencies. See [Go API integration](docs/api-integration.md) for the confirmed backend routes and payload gaps.

Each workspace has a standalone build, selected through `pnpm build:admin`, `pnpm build:cashier` or `pnpm build:display`. The deployment templates under `deploy` require a synchronized lockfile and build verification before release.
