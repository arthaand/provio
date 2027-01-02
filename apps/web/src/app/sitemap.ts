import type { MetadataRoute } from "next";
import { absoluteUrl } from "@/lib/seo/site";

// The public, indexable pages. Signed-in pages are left out (and noindex).
export default function sitemap(): MetadataRoute.Sitemap {
  const now = new Date();
  return [
    { url: absoluteUrl("/"), lastModified: now, changeFrequency: "weekly", priority: 1 },
    { url: absoluteUrl("/pricing"), lastModified: now, changeFrequency: "weekly", priority: 0.9 },
    { url: absoluteUrl("/register"), lastModified: now, changeFrequency: "monthly", priority: 0.7 },
    { url: absoluteUrl("/affiliate/login"), lastModified: now, changeFrequency: "monthly", priority: 0.5 },
    { url: absoluteUrl("/privacy"), lastModified: now, changeFrequency: "yearly", priority: 0.3 },
    { url: absoluteUrl("/terms"), lastModified: now, changeFrequency: "yearly", priority: 0.3 },
  ];
}
