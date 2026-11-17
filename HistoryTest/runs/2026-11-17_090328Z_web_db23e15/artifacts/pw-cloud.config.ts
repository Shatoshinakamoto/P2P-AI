// Throwaway Playwright config for this cloud container: the project pins a Playwright whose browser build differs,
// so point it at the preinstalled Chromium. Everything else comes from the project's config.
import base from "/home/user/P2P-AI/P2P-AI-Web/TypeScript/playwright.config";
export default { ...base, testDir: "/home/user/P2P-AI/P2P-AI-Web/TypeScript/tests/e2e",
  use: { ...base.use, launchOptions: { executablePath: "/opt/pw-browsers/chromium" } } };
