import type { Config } from "tailwindcss";

const config: Config = {
  content: ["./app/**/*.{ts,tsx}", "./components/**/*.{ts,tsx}", "./lib/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        // 企业安全产品风格：深海军蓝侧边栏 + 浅色内容区
        navy: {
          950: "#0b1220",
          900: "#101a2e",
          800: "#16233c",
          700: "#1f3864",
        },
        brand: {
          50: "#eef4ff",
          100: "#dbe6fe",
          500: "#3b6fe0",
          600: "#2f5cc4",
          700: "#1f3864",
        },
      },
      fontFamily: {
        sans: [
          "-apple-system", "BlinkMacSystemFont", "Segoe UI", "PingFang SC",
          "Hiragino Sans GB", "Microsoft YaHei", "sans-serif",
        ],
        mono: ["ui-monospace", "SFMono-Regular", "Menlo", "Consolas", "monospace"],
      },
    },
  },
  plugins: [],
};
export default config;