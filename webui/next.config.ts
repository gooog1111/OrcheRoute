import type { NextConfig } from "next";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

type ReleaseMetadata = { version: string; channel: "stable" };

const release = JSON.parse(
  readFileSync(resolve(process.cwd(), "../release.json"), "utf8"),
) as ReleaseMetadata;

if (!/^\d+\.\d+\.\d+$/.test(release.version) || release.channel !== "stable") {
  throw new Error("release.json must describe a stable version");
}

const nextConfig: NextConfig = {
  output: "export",
  trailingSlash: true,
  images: { unoptimized: true },
  generateBuildId: async () => "orcheroute-static",
  env: {
    NEXT_PUBLIC_ORCHEROUTE_VERSION: release.version,
  },
};

export default nextConfig;
