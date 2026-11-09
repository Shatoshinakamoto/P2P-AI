import next from "eslint-config-next/core-web-vitals";

const config = [
  ...next,
  // Fetch-on-mount via async helpers is the intended pattern here (no data library); the rule is too strict for it.
  { rules: { "react-hooks/set-state-in-effect": "off" } },
  { ignores: [".next/**", "node_modules/**", "data/**", "playwright-report/**", "test-results/**"] },
];
export default config;
