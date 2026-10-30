import { json, open } from "@/lib/http";

export const GET = open(async () => json({ version: "0.6.0-p2p" }));
