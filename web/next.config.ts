import type { NextConfig } from "next";
import os from "os";
import { normalizeApiBase } from "./src/lib/api-base";

const cpuCount = Math.max(1, Math.min(4, os.cpus().length - 1));

const apiUrl = process.env.API_URL?.trim();

if (!apiUrl) {
  throw new Error("缺少环境变量 API_URL，无法为前端配置后端地址");
}

const apiBase = normalizeApiBase(apiUrl);

const nextConfig: NextConfig = {
  output: "standalone",
  // 不再通过 env 把后端内网地址内联进前端包；服务端代码运行时直接读取 process.env.API_URL
  async rewrites() {
    // 浏览器 /api/* → 后端 /api/*（API_URL 带不带 /api 都正确）
    return [
      {
        source: "/api/:path*",
        destination: `${apiBase}/api/:path*`,
      },
    ];
  },
  async headers() {
    // 让浏览器发送系统主题提示（Sec-CH-Prefers-Color-Scheme），
    // SSR 才能对"跟随系统"用户直接输出正确主题，避免首屏闪烁
    return [
      {
        source: "/:path*",
        headers: [
          { key: "Accept-CH", value: "Sec-CH-Prefers-Color-Scheme" },
          // 禁止被其它站点嵌入 iframe，防止点击劫持（如诱导点击后台的清空数据按钮）
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          { key: "Content-Security-Policy", value: "frame-ancestors 'self'" },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
        ],
      },
    ];
  },
  turbopack: {
    rules: {
      "*.module.less": {
        loaders: ["less-loader"],
        as: "*.module.css",
      },
    },
  },
  experimental: {
    cpus: cpuCount,
  },
};

export default nextConfig;
