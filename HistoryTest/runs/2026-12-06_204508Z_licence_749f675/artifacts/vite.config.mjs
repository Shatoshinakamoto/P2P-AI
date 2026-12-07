export default { root: new URL(".", import.meta.url).pathname, oxc: { jsx: { runtime: "automatic" } }, build: { outDir: "/tmp/panelh/dist", emptyOutDir: true, target: "es2022" }, logLevel: "warn" };
