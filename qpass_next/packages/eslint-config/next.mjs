import nextVitals from "eslint-config-next/core-web-vitals"
import nextTypescript from "eslint-config-next/typescript"

export default [
  ...nextVitals,
  ...nextTypescript,
  { ignores: [".next/**", "out/**", "next-env.d.ts"] },
  {
    rules: {
      "no-restricted-imports": ["error", { patterns: ["**/apps/admin/**", "**/apps/cashier/**", "**/apps/display/**"] }],
    },
  },
]
