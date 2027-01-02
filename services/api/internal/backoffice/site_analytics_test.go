package backoffice

import (
	"testing"
	"time"
)

func TestDetectBot(t *testing.T) {
	cases := map[string]string{
		"Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; GPTBot/1.2; +https://openai.com/gptbot)": "GPTBot",
		"Mozilla/5.0 (compatible; PerplexityBot/1.0; +https://perplexity.ai/perplexitybot)":                      "PerplexityBot",
		"Mozilla/5.0 (compatible; ClaudeBot/1.0; +claudebot@anthropic.com)":                                      "ClaudeBot",
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)":                               "Googlebot",
		"Mozilla/5.0 (compatible; bingbot/2.0; +http://www.bing.com/bingbot.htm)":                                "Bingbot",
		"Mozilla/5.0 (compatible; SomeNewCrawler/0.1)":                                                           "Other bot",
		"": "Other bot",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Version/17.0 Mobile/15E148 Safari/604.1": "",
	}
	for ua, want := range cases {
		if got := DetectBot(ua); got != want {
			t.Errorf("DetectBot(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestPageviewNormalising(t *testing.T) {
	if got := cleanPath("/pricing?utm_source=ig#plans"); got != "/pricing" {
		t.Errorf("cleanPath = %q", got)
	}
	if got := cleanPath("https://evil.example/x"); got != "" {
		t.Errorf("absolute URL accepted as path: %q", got)
	}
	if got := referrerHost("https://www.google.com/search?q=x", "provio.co.id"); got != "google.com" {
		t.Errorf("referrerHost = %q", got)
	}
	if got := referrerHost("https://provio.co.id/pricing", "provio.co.id"); got != "" {
		t.Errorf("own site counted as referrer: %q", got)
	}
	day := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	a := visitorHash("1.2.3.4", "ua", day)
	if a != visitorHash("1.2.3.4", "ua", day.Add(time.Hour)) || a == visitorHash("1.2.3.4", "ua", day.AddDate(0, 0, 1)) || len(a) != 32 {
		t.Error("visitor hash must be stable within a day and change across days")
	}
	if deviceOf("Mozilla/5.0 (Linux; Android 14) Mobile") != "mobile" || browserOf("Mozilla/5.0 Chrome/120 Safari/537") != "Chrome" {
		t.Error("device/browser detection")
	}
}
