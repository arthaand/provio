package reports

import (
	"bytes"
	"fmt"
	"html/template"
	"regexp"
	"slices"
	"strings"
	"time"
)

var monthNames = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
var dayNames = []string{"Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu", "Minggu"}

func dateLabel(d time.Time) string {
	return fmt.Sprintf("%d %s %d", d.Day(), monthNames[d.Month()-1][:3], d.Year())
}

func rangeLabel(from, to time.Time) string {
	if from.Equal(to) {
		return dayNames[isoWeekday(from)-1] + ", " + dateLabel(from)
	}
	if from.Day() == 1 && to.AddDate(0, 0, 1).Equal(from.AddDate(0, 1, 0)) {
		return monthNames[from.Month()-1] + " " + fmt.Sprint(from.Year())
	}
	return dateLabel(from) + " – " + dateLabel(to)
}

var frequencyNames = map[Frequency]string{Daily: "Harian", Weekly: "Mingguan", Monthly: "Bulanan"}

// Message is a rendered report.
type Message struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"-"`
}

type viewSection struct {
	Label   string
	Rows    [][]Metric // pairs, for the two-column table e-mail clients can lay out
	Metrics []Metric
	Lists   []List
}

type view struct {
	Name, Merchant, Frequency, Period, Compared, Stores, Products, URL string
	Test                                                               bool
	Sections                                                           []viewSection
	Notes                                                              []string
}

func buildView(c Config, d *data, merchant, stores, url string, test bool) view {
	v := view{Name: c.Name, Merchant: merchant, Stores: stores, URL: url, Test: test, Frequency: frequencyNames[c.Frequency],
		Period: rangeLabel(d.period.From, d.period.To), Notes: d.notes}
	if d.hasPrev || d.hasPrevAds {
		v.Compared = rangeLabel(d.period.CompFrom, d.period.CompTo)
	}
	chosen := map[string]bool{}
	for _, k := range c.Items {
		chosen[k] = true
	}
	for _, s := range catalog {
		vs := viewSection{Label: s.label}
		for _, it := range s.items {
			switch {
			case !chosen[it.key]:
			case it.metric != nil:
				vs.Metrics = append(vs.Metrics, it.metric(d))
			default:
				vs.Lists = append(vs.Lists, it.list(d))
			}
		}
		for i := 0; i < len(vs.Metrics); i += 2 {
			vs.Rows = append(vs.Rows, vs.Metrics[i:min(i+2, len(vs.Metrics))])
		}
		if len(vs.Metrics)+len(vs.Lists) > 0 {
			v.Sections = append(v.Sections, vs)
		}
	}
	return v
}

func render(v view) (Message, error) {
	msg := Message{Subject: fmt.Sprintf("%s · %s · %s", v.Name, v.Merchant, v.Period)}
	if v.Test {
		msg.Subject = "[TES] " + msg.Subject
	}
	var b bytes.Buffer
	if err := htmlTemplate.Execute(&b, v); err != nil {
		return msg, fmt.Errorf("render report: %w", err)
	}
	msg.HTML, msg.Text = b.String(), plainText(v)
	return msg, nil
}

func plainText(v view) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line("%s", strings.ToUpper(v.Name))
	line("%s · Laporan %s", v.Merchant, v.Frequency)
	line("Periode: %s", v.Period)
	if v.Compared != "" {
		line("Dibandingkan: %s", v.Compared)
	}
	line("Toko: %s", v.Stores)
	if v.Products != "" {
		line("Produk: %s", v.Products)
	}
	for _, s := range v.Sections {
		line("\n== %s ==", s.Label)
		for _, m := range s.Metrics {
			extra := ""
			if m.Change != "" {
				extra = " (" + m.Change + ")"
			}
			if m.Note != "" {
				extra += " - " + m.Note
			}
			line("%s: %s%s", m.Label, m.Value, extra)
		}
		for _, l := range s.Lists {
			line("\n%s", l.Title)
			if len(l.Rows)+len(l.Cards) == 0 {
				line("- %s", l.Empty)
			}
			for _, r := range l.Rows {
				parts := []string{r.Text}
				if r.Detail != "" {
					parts = append(parts, "("+r.Detail+")")
				}
				if r.Value != "" {
					parts = append(parts, r.Value)
				}
				if r.Share != "" {
					parts = append(parts, "["+r.Share+"]")
				}
				indent := ""
				if r.Sub {
					indent = "   "
				}
				line("%s- %s", indent, strings.Join(parts, " "))
			}
			for _, c := range l.Cards {
				line("- %s (%s): laba %s, %s", c.Name, c.Sub, c.Value, c.ValueNote)
				var parts []string
				for _, m := range slices.Concat(c.Cells...) {
					part := m.Label + " " + m.Value
					if m.Note != "" {
						part += " (" + m.Note + ")"
					}
					parts = append(parts, part)
				}
				line("   %s", strings.Join(parts, " · "))
				if c.Detail != "" {
					line("   %s", c.Detail)
				}
			}
			if l.Note != "" {
				line("%s", l.Note)
			}
		}
	}
	for _, n := range v.Notes {
		line("\nCatatan: %s", n)
	}
	line("\nBuka PROViO: %s", v.URL)
	return b.String()
}

// E-mail clients ignore style sheets and flexbox, so this is tables with
// inline styles, 640 px wide and fluid below.
// The indentation is dropped: Gmail cuts off messages above 102 KB.
var htmlTemplate = template.Must(template.New("report").Parse(templateIndent.ReplaceAllString(`<!DOCTYPE html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Name}}</title></head>
<body style="margin:0;padding:0;background:#eef2f8;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Arial,sans-serif;color:#0b1437;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#eef2f8;"><tr><td align="center" style="padding:24px 10px;">
<table role="presentation" width="640" cellpadding="0" cellspacing="0" style="width:100%;max-width:640px;background:#ffffff;border-radius:14px;overflow:hidden;border:1px solid #dfe6f2;">
<tr><td style="background:#0f2a6b;padding:24px 26px;color:#ffffff;">
  <div style="font-size:13px;color:#b9c9f3;">PROViO · Laporan {{.Frequency}}</div>
  <div style="font-size:22px;line-height:1.3;font-weight:700;margin-top:4px;">{{.Name}}</div>
  <div style="font-size:14px;margin-top:8px;">{{.Merchant}} · {{.Period}}</div>
  <div style="font-size:12.5px;color:#b9c9f3;margin-top:4px;">Toko: {{.Stores}}{{if .Compared}} · dibandingkan {{.Compared}}{{end}}</div>{{if .Products}}
  <div style="font-size:12.5px;line-height:1.45;color:#b9c9f3;margin-top:4px;">Produk: {{.Products}}</div>{{end}}
</td></tr>
{{if .Test}}<tr><td style="background:#fff7e0;padding:10px 26px;font-size:13px;color:#7a4b05;">Ini email tes dari Pengaturan PROViO. Angkanya asli, pengirimannya di luar jadwal.</td></tr>{{end}}
{{range .Sections}}
<tr><td style="padding:22px 26px 0;">
  <div style="font-size:16px;font-weight:700;color:#0f2a6b;padding-bottom:8px;border-bottom:2px solid #dfe6f2;">{{.Label}}</div>
  {{if .Rows}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0">
  {{range .Rows}}<tr>{{range .}}<td width="50%" valign="top" style="padding:12px 10px 12px 0;border-bottom:1px solid #eef2f8;">
      <div style="font-size:12.5px;color:#44527a;">{{.Label}}</div>
      <div style="font-size:18px;line-height:1.35;font-weight:700;margin-top:2px;">{{.Value}}{{if .Change}} <span style="font-size:12px;font-weight:700;white-space:nowrap;color:{{if .Good}}#0b7a3b{{else}}#b91c1c{{end}};">{{.Change}}</span>{{end}}</div>
      {{if .Note}}<div style="font-size:11.5px;line-height:1.4;color:#5b6b8c;margin-top:2px;">{{.Note}}</div>{{end}}
    </td>{{end}}{{if eq (len .) 1}}<td width="50%" style="border-bottom:1px solid #eef2f8;"></td>{{end}}</tr>{{end}}
  </table>{{end}}
  {{range .Lists}}<div style="font-size:13px;font-weight:700;margin-top:16px;">{{.Title}}</div>
  {{if .Rows}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="font-size:13px;margin-top:4px;">
  {{range .Rows}}<tr><td valign="top" style="padding:{{if .Sub}}4px 10px 4px 16px;font-size:12.5px;color:#44527a{{else}}7px 10px 7px 0{{end}};border-bottom:1px solid #eef2f8;{{if .Strong}}font-weight:700;background:#f5f8fe;{{end}}">{{.Text}}{{if .Detail}}<div style="font-size:11.5px;line-height:1.45;font-weight:400;color:#5b6b8c;margin-top:1px;">{{.Detail}}</div>{{end}}</td>
    {{if .Value}}<td align="right" valign="top" style="padding:{{if .Sub}}4px 0;font-size:12.5px;color:#44527a{{else}}7px 0{{end}};border-bottom:1px solid #eef2f8;white-space:nowrap;{{if .Strong}}background:#f5f8fe;{{end}}font-weight:{{if .Strong}}700{{else if .Sub}}400{{else}}600{{end}};">{{.Value}}{{if .Share}} <span style="font-size:11.5px;font-weight:400;color:#5b6b8c;">{{.Share}}</span>{{end}}</td>{{else}}<td style="border-bottom:1px solid #eef2f8;"></td>{{end}}</tr>{{end}}
  </table>{{else if .Cards}}{{range .Cards}}<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top:10px;border:1px solid #dfe6f2;border-radius:10px;">
    <tr><td style="padding:12px 12px 0;"><table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr>
      {{if .Image}}<td width="52" valign="top"><img src="{{.Image}}" width="42" height="42" alt="" style="display:block;border-radius:8px;border:1px solid #eef2f8;"></td>{{end}}
      <td valign="top" style="font-size:13px;line-height:1.4;font-weight:700;padding-right:10px;">{{.Name}}<div style="font-size:11.5px;font-weight:400;color:#5b6b8c;">{{.Sub}}</div></td>
      <td align="right" valign="top" style="font-size:14px;font-weight:700;white-space:nowrap;color:{{if .Loss}}#b91c1c{{else}}#0b7a3b{{end}};">{{.Value}}<div style="font-size:11.5px;font-weight:400;color:#5b6b8c;">{{.ValueNote}}</div></td>
    </tr></table></td></tr>
    <tr><td style="padding:2px 12px 12px;"><table role="presentation" width="100%" cellpadding="0" cellspacing="0">{{range .Cells}}<tr>{{range .}}
      <td width="33%" valign="top" style="padding:8px 6px 0 0;font-size:11.5px;line-height:1.4;color:#5b6b8c;">{{.Label}}<div style="font-size:12.5px;font-weight:600;color:#0b1437;">{{.Value}}</div>{{.Note}}</td>{{end}}</tr>{{end}}</table>
      {{if .Detail}}<div style="font-size:11.5px;color:#7a4b05;margin-top:8px;">{{.Detail}}</div>{{end}}</td></tr>
  </table>{{end}}{{else}}<div style="font-size:12.5px;color:#5b6b8c;margin-top:4px;">{{.Empty}}</div>{{end}}{{if .Note}}<div style="font-size:12px;color:#5b6b8c;margin-top:8px;">{{.Note}}</div>{{end}}{{end}}
</td></tr>{{end}}
{{if .Notes}}<tr><td style="padding:20px 26px 0;"><div style="background:#f5f8fe;border:1px solid #dfe6f2;border-radius:10px;padding:12px 14px;font-size:12px;line-height:1.55;color:#44527a;">
  {{range .Notes}}<div>{{.}}</div>{{end}}</div></td></tr>{{end}}
<tr><td align="center" style="padding:24px 26px;"><a href="{{.URL}}" style="display:inline-block;background:#1652f0;color:#ffffff;text-decoration:none;font-size:14px;font-weight:700;padding:12px 26px;border-radius:10px;">Buka PROViO</a></td></tr>
<tr><td style="background:#f5f8fe;padding:16px 26px;border-top:1px solid #dfe6f2;font-size:11.5px;line-height:1.55;color:#5b6b8c;">
  Email otomatis untuk {{.Merchant}}. Berisi data internal, jangan diteruskan ke pihak luar. Penerima dan jadwal diatur pemilik akun di Pengaturan › Laporan Email.
</td></tr>
</table></td></tr></table></body></html>`, "")))

var templateIndent = regexp.MustCompile(`\s*\n\s*`)
