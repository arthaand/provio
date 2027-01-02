import type { MetadataRoute } from "next";
import { absoluteUrl, SITE_URL } from "@/lib/seo/site";

// Signed-in areas and technical routes are not for crawlers; the public pages,
// /llms.txt and the sitemap are. Search and AI assistants (Google, Bing,
// ChatGPT, Claude, Perplexity, Gemini, Apple) are named explicitly so PROViO
// can be found and cited by them; the same rules apply to every crawler.
const PRIVATE = [
  "/api/",
  "/dashboard",
  "/backoffice",
  "/affiliate/dashboard",
  "/affiliate/commissions",
  "/affiliate/payouts",
  "/affiliate/profile",
  "/affiliate/referrals",
  "/affiliate/help",
  "/accept-invite",
  "/forgot-password",
];

const NAMED_CRAWLERS = [
  "Googlebot",
  "Bingbot",
  "GPTBot",
  "OAI-SearchBot",
  "ChatGPT-User",
  "ClaudeBot",
  "Claude-SearchBot",
  "Claude-User",
  "PerplexityBot",
  "Perplexity-User",
  "Google-Extended",
  "Applebot",
  "Applebot-Extended",
  "DuckDuckBot",
];

export default function robots(): MetadataRoute.Robots {
  const rule = { allow: ["/", "/llms.txt"], disallow: PRIVATE };
  return {
    rules: [{ userAgent: NAMED_CRAWLERS, ...rule }, { userAgent: "*", ...rule }],
    sitemap: absoluteUrl("/sitemap.xml"),
    host: SITE_URL,
  };
}
