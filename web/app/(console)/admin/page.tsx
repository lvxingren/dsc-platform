"use client";

// /admin 入口：按角色跳转到首个有权的二级页。
import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { getUser } from "@/lib/api";

export default function AdminIndex() {
  const router = useRouter();
  useEffect(() => {
    const role = getUser()?.role || "";
    router.replace(role === "admin" ? "/admin/users" : role === "auditor" ? "/admin/audit" : "/admin/rules");
  }, [router]);
  return null;
}