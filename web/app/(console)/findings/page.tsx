"use client";

// 旧路由兼容：分级清单已移入资产目录二级导航。
import { Suspense, useEffect } from "react";
import { useRouter, useSearchParams } from "next/navigation";

function Redirect() {
  const router = useRouter();
  const params = useSearchParams();
  useEffect(() => {
    const q = params.toString();
    router.replace(`/assets/findings${q ? `?${q}` : ""}`);
  }, [router, params]);
  return null;
}

export default function FindingsLegacy() {
  return (
    <Suspense fallback={null}>
      <Redirect />
    </Suspense>
  );
}