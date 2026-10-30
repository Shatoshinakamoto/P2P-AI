// API route for authentication
import { NextResponse } from "next/server";
import { cookies } from "next/headers";
import { db } from "@/db";
import { users } from "@/db/schema";
import { eq } from "drizzle-orm";

export async function POST(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const action = searchParams.get("action");

    if (action === "login") {
      const body = await req.json();
      const { email, password } = body;

      // Demo: simple login - in production, verify password hash
      const [user] = await db.select().from(users).where(eq(users.email, email)).limit(1);

      if (!user) {
        // Auto-create demo user if not exists
        const [newUser] = await db.insert(users).values({
          email,
          name: email.split("@")[0],
          role: email.includes("admin") ? "admin" : "user",
        }).returning();

        const cookieStore = await cookies();
        cookieStore.set("p2p-session", JSON.stringify({
          id: newUser.id,
          email: newUser.email,
          name: newUser.name,
          role: newUser.role,
        }), {
          httpOnly: true,
          secure: process.env.NODE_ENV === "production",
          sameSite: "lax",
          maxAge: 60 * 60 * 24 * 7, // 7 days
        });

        return NextResponse.json({ user: newUser, token: `p2p_session_${newUser.id}` });
      }

      const cookieStore = await cookies();
      cookieStore.set("p2p-session", JSON.stringify({
        id: user.id,
        email: user.email,
        name: user.name,
        role: user.role,
      }), {
        httpOnly: true,
        secure: process.env.NODE_ENV === "production",
        sameSite: "lax",
        maxAge: 60 * 60 * 24 * 7,
      });

      return NextResponse.json({ user, token: `p2p_session_${user.id}` });
    }

    if (action === "register") {
      const body = await req.json();
      const { email, name, role } = body;

      // Check if user exists
      const existing = await db.select().from(users).where(eq(users.email, email)).limit(1);
      if (existing.length > 0) {
        return NextResponse.json({ error: "User already exists" }, { status: 409 });
      }

      const [newUser] = await db.insert(users).values({
        email,
        name: name || email.split("@")[0],
        role: role || "user",
      }).returning();

      const cookieStore = await cookies();
      cookieStore.set("p2p-session", JSON.stringify({
        id: newUser.id,
        email: newUser.email,
        name: newUser.name,
        role: newUser.role,
      }), {
        httpOnly: true,
        secure: process.env.NODE_ENV === "production",
        sameSite: "lax",
        maxAge: 60 * 60 * 24 * 7,
      });

      return NextResponse.json({ user: newUser, token: `p2p_session_${newUser.id}` });
    }

    return NextResponse.json({ error: "Unknown action" }, { status: 400 });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function DELETE(req: Request) {
  try {
    const cookieStore = await cookies();
    cookieStore.delete("p2p-session");
    return NextResponse.json({ success: true });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}
