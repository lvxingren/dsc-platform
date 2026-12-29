/** @type {import('next').NextConfig} */
// NEXT_OUTPUT=export：一体化单二进制模式（静态产物 embed 进 Go）；
// 默认 standalone：docker/开发模式（next start + /api 同源代理）。
const output = process.env.NEXT_OUTPUT || "standalone";

const nextConfig = {
  output,
  ...(output === "export"
    ? {}
    : {
        async rewrites() {
          // 开发/容器内统一走同源 /api 代理，避免 CORS 与凭据暴露
          const target = process.env.API_PROXY_TARGET || "http://127.0.0.1:8080";
          return [{ source: "/api/:path*", destination: `${target}/api/:path*` }];
        },
      }),
};

module.exports = nextConfig;