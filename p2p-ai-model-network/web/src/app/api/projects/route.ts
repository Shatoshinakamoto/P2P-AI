// API route for projects - CRUD and membership management
import { NextResponse } from "next/server";
import { db } from "@/db";
import { projects, projectMembers, users, messages, jobs } from "@/db/schema";
import { eq, and, count, sum, desc, asc } from "drizzle-orm";

export async function GET(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const userId = searchParams.get("userId");
    const projectId = searchParams.get("projectId");

    if (projectId) {
      // Get single project with members
      const [project] = await db.select().from(projects).where(eq(projects.id, parseInt(projectId)));
      if (!project) {
        return NextResponse.json({ error: "Project not found" }, { status: 404 });
      }
      const members = await db
        .select({ id: projectMembers.id, userId: projectMembers.userId, userName: users.name, userEmail: users.email, role: projectMembers.role, joinedAt: projectMembers.joinedAt })
        .from(projectMembers)
        .innerJoin(users, eq(projectMembers.userId, users.id))
        .where(eq(projectMembers.projectId, parseInt(projectId)));
      return NextResponse.json({ project: { ...project, memberCount: members.length }, members });
    }

    if (userId) {
      // Get projects user is a member of
      const userProjects = await db
        .select({ id: projects.id, name: projects.name, description: projects.description, ownerId: projects.ownerId, isPublic: projects.isPublic, maxTokensPerMonth: projects.maxTokensPerMonth, maxRequestsPerMonth: projects.maxRequestsPerMonth, maxConcurrentRequests: projects.maxConcurrentRequests, allowedModels: projects.allowedModels, createdAt: projects.createdAt, updatedAt: projects.updatedAt, role: projectMembers.role })
        .from(projects)
        .innerJoin(projectMembers, eq(projects.id, projectMembers.projectId))
        .where(eq(projectMembers.userId, parseInt(userId)));
      return NextResponse.json({ projects: userProjects });
    }

    // Get all public projects + user's private projects
    const allProjects = await db.select().from(projects).where(eq(projects.isPublic, true));
    return NextResponse.json({ projects: allProjects });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function POST(req: Request) {
  try {
    const body = await req.json();
    const [project] = await db.insert(projects).values({
      name: body.name,
      description: body.description || "",
      ownerId: body.ownerId,
      isPublic: body.isPublic || false,
      maxTokensPerMonth: body.maxTokensPerMonth || null,
      maxRequestsPerMonth: body.maxRequestsPerMonth || null,
      maxConcurrentRequests: body.maxConcurrentRequests || 5,
      allowedModels: body.allowedModels || null,
    }).returning();

    // Auto-add owner as project owner
    await db.insert(projectMembers).values({
      projectId: project.id,
      userId: body.ownerId,
      role: "owner",
    });

    return NextResponse.json({ project });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function PATCH(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const projectId = searchParams.get("id");
    const body = await req.json();

    const [project] = await db.update(projects).set({
      name: body.name,
      description: body.description,
      isPublic: body.isPublic,
      maxTokensPerMonth: body.maxTokensPerMonth,
      maxRequestsPerMonth: body.maxRequestsPerMonth,
      maxConcurrentRequests: body.maxConcurrentRequests,
      allowedModels: body.allowedModels,
      updatedAt: new Date(),
    }).where(eq(projects.id, parseInt(projectId!))).returning();

    return NextResponse.json({ project });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function DELETE(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const projectId = searchParams.get("id");
    await db.delete(projects).where(eq(projects.id, parseInt(projectId!)));
    return NextResponse.json({ success: true });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

// Project member management
export async function PUT(req: Request) {
  try {
    const body = await req.json();
    const { projectId, userId, role } = body;

    const [member] = await db.insert(projectMembers).values({
      projectId,
      userId,
      role,
    }).onConflictDoUpdate({
      target: [projectMembers.projectId, projectMembers.userId],
      set: { role },
    }).returning();

    return NextResponse.json({ member });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}

export async function DELETE_MEMBER(req: Request) {
  try {
    const { searchParams } = new URL(req.url);
    const projectId = searchParams.get("projectId");
    const userId = searchParams.get("userId");

    await db.delete(projectMembers).where(and(eq(projectMembers.projectId, parseInt(projectId!)), eq(projectMembers.userId, parseInt(userId!))));
    return NextResponse.json({ success: true });
  } catch (err) {
    return NextResponse.json({ error: err instanceof Error ? err.message : "Unknown error" }, { status: 500 });
  }
}
