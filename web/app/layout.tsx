import type { Metadata } from "next";
import "./globals.css";
import { DialogProvider } from "@/components/dialog";

export const metadata: Metadata = {
  title: "数据分类分级平台",
  description: "只读旁路的数据资产探测与敏感数据分类分级平台（GB/T 43697-2024）",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="zh-CN">
      <body>
        <DialogProvider>{children}</DialogProvider>
      </body>
    </html>
  );
}