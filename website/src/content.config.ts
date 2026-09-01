import { defineCollection, z } from "astro:content";
import { glob } from "astro/loaders";

const docs = defineCollection({
  loader: glob({ pattern: "**/*.md", base: "../docs" }),
  schema: z.object({
    title: z.string().optional(),
    description: z.string().optional(),
    order: z.number().default(99),
  }),
});

export const collections = { docs };
