/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";
import { apiTarget } from "./apiTarget";

export default defineConfig(({ mode }) => ({
  plugins: [react()],
  server: {
    // Kök klasördeki .env'den yalnız API_PORT alınır; kabukta verilen değer önce gelir.
    proxy: { "/api": apiTarget(loadEnv(mode, "..", "API_PORT").API_PORT) },
  },
  test: {
    environment: "jsdom",
    globals: true,
    css: true, // varsayılan, .css dosyalarını (?raw dahil) boş verir; düzen testi gerçek içeriği okur
    setupFiles: ["./src/setupTests.ts"],
  },
}));
