import { defineConfig } from "astro/config";
import mdx from "@astrojs/mdx";
import tailwindcss from "@tailwindcss/vite";
import { remarkDocLinks } from "./src/plugins/remarkDocLinks";

export default defineConfig({
  site: "https://squix.eduardofuncao.com",
  integrations: [mdx()],
  markdown: {
    remarkPlugins: [remarkDocLinks],
  },
  vite: {
    plugins: [tailwindcss()],
  },
});
