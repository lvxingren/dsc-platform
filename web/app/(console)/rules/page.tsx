"use client";

// 旧路由兼容：规则库已移入系统管理二级导航。
import { Suspense, useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";

function Redirect() {
  const router = useRouter();
  const params = useSearchParams();
  useEffect(() => {
    const q = params.toString();
    router.replace(`/admin/rules${q ? `?${q}` : ""}`);
  }, [router, params]);
  return null;
}

export default function RulesLegacy() {
  return (
    <Suspense fallback={null}>
      <Redirect />
    </Suspense>
  );
}