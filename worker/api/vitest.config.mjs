import { defineConfig } from "vitest/config";
import { cloudflareTest, readD1Migrations } from "@cloudflare/vitest-plugin";

export default defineConfig({
  plugins: [
    cloudflareTest({
      wrangler: {configPath: "./wrangler.jsonc"},
      miniflare: {
        bindings: {
          MAIL_DATA_KEY: Buffer.alloc(32, 7).toString("base64url"),
          GOOGLE_CLIENT_ID: "test-client",
          GOOGLE_CLIENT_SECRET: "test-secret",
          MAIL_PUBSUB_TOKEN: "test-push",
          TEST_MIGRATIONS: [
            ...await readD1Migrations("../../crates/server/src"),
            ...await readD1Migrations(".")
          ]
        }
      }
    })
  ]
});
