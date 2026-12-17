export function AppVersion({ version }: { version: string }) {
  return <span className="whitespace-nowrap text-xs tabular-nums text-muted-foreground">App v{version}</span>
}
