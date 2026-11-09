// File: decentralized/web/src/main.tsx
// Purpose: entry point; mounts the app. No inline scripts or styles are injected (the gateway's CSP forbids them).
import { createRoot } from "react-dom/client";
import { App } from "./App";
import "./styles.css";

createRoot(document.getElementById("root")!).render(<App />);
