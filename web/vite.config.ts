/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: { "/api": "http://localhost:8080" },
  },
  test: {
    environment: "jsdom",
    globals: true,
    css: true, // varsayılan, .css dosyalarını (?raw dahil) boş verir; düzen testi gerçek içeriği okur
    setupFiles: ["./src/setupTests.ts"],
  },
});
