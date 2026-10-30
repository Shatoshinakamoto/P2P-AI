import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "P2P AI Network",
  description: "Chat with models served by a community-powered, 4-cluster distributed inference network.",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body className="min-h-screen antialiased">{children}</body>
    </html>
  );
}
