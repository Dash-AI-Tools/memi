package web

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dash-AI-Tools/memi/internal/core"
)

// fieldVal is one formatted field value ready for a template. Exactly one of
// Items (badges), Link (anchor) or Text is meaningful.
type fieldVal struct {
	Key, Label string
	Kind       core.FieldKind
	Text       string
	Link       string
	Href       string // internal link (entry page)
	Items      []string
}

// Empty reports whether there is nothing to show.
func (f fieldVal) Empty() bool { return f.Text == "" && f.Link == "" && len(f.Items) == 0 }

var currencySymbols = map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "INR": "₹", "CNY": "¥"}

// groupDigits inserts thousands separators into the integer part of s.
func groupDigits(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String()
	if hasFrac {
		out += "." + frac
	}
	if neg {
		out = "-" + out
	}
	return out
}

// formatNumber renders n with at most maxDec decimals, no trailing zeros.
func formatNumber(n float64, maxDec int) string {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return "-"
	}
	s := strconv.FormatFloat(n, 'f', maxDec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return groupDigits(s)
}

// formatMoney renders an amount with its currency: "$1,234.50" or "CHF 12.00".
func formatMoney(n float64, currency string) string {
	s := groupDigits(strconv.FormatFloat(n, 'f', 2, 64))
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	cur := strings.ToUpper(currency)
	out := ""
	if sym, ok := currencySymbols[cur]; ok {
		out = sym + s
	} else if cur != "" {
		out = cur + " " + s
	} else {
		out = s
	}
	if neg {
		out = "-" + out
	}
	return out
}

func formatDate(s string) string {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Format("2 Jan 2006")
	}
	return s
}

func formatDateTimeIn(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2 Jan 2006, 15:04")
}

// formatAt renders an entry's primary date in the collection timezone. Date-only
// type fields show just the day.
func formatAt(e core.Entry, t *core.EntryType, loc *time.Location) string {
	if t != nil && t.DateField != "" {
		if f, ok := fieldByKey(t, t.DateField); ok && f.Kind == core.KindDate {
			return e.At.In(loc).Format("2 Jan 2006")
		}
	}
	return formatDateTimeIn(e.At, loc)
}

func fieldByKey(t *core.EntryType, key string) (core.FieldDef, bool) {
	if t == nil {
		return core.FieldDef{}, false
	}
	for _, f := range t.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return core.FieldDef{}, false
}

func humanKey(k string) string {
	s := strings.ReplaceAll(k, "_", " ")
	if s == "" {
		return s
	}
	return upperFirst(s)
}

// formatField renders the stored value of f in e's data; ok is false when the
// entry has no value for it.
func formatField(f core.FieldDef, e core.Entry, c *core.Collection) (fieldVal, bool) {
	fv := fieldVal{Key: f.Key, Label: f.Label, Kind: f.Kind}
	if fv.Label == "" {
		fv.Label = humanKey(f.Key)
	}
	v, present := e.Data[f.Key]
	if !present || v == nil {
		return fv, false
	}
	switch f.Kind {
	case core.KindMoney:
		n, ok := toNum(v)
		if !ok {
			fv.Text = fmt.Sprint(v)
			break
		}
		cur := f.Currency
		if cur == "" {
			cur = c.Currency
		}
		fv.Text = formatMoney(n, cur)
	case core.KindNumber:
		if n, ok := toNum(v); ok {
			fv.Text = formatNumber(n, 6)
		} else {
			fv.Text = fmt.Sprint(v)
		}
	case core.KindDate:
		fv.Text = formatDate(fmt.Sprint(v))
	case core.KindDateTime:
		s := fmt.Sprint(v)
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			fv.Text = formatDateTimeIn(t, c.Location())
		} else {
			fv.Text = s
		}
	case core.KindBoolean:
		if b, ok := v.(bool); ok && b {
			fv.Text = "Yes"
		} else {
			fv.Text = "No"
		}
	case core.KindMultiSelect:
		switch x := v.(type) {
		case []any:
			for _, it := range x {
				fv.Items = append(fv.Items, fmt.Sprint(it))
			}
		case []string:
			fv.Items = x
		default:
			fv.Items = []string{fmt.Sprint(v)}
		}
		if len(fv.Items) == 0 {
			return fv, false
		}
	case core.KindPerson:
		id := fmt.Sprint(v)
		if n := e.People[id]; n != "" {
			fv.Text = n
		} else {
			fv.Text = "Former member"
		}
	case core.KindURL:
		fv.Text = fmt.Sprint(v)
		fv.Link = fv.Text
	default:
		fv.Text = fmt.Sprint(v)
	}
	if fv.Empty() {
		return fv, false
	}
	return fv, true
}

func toNum(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		n, err := strconv.ParseFloat(x, 64)
		return n, err == nil
	}
	return 0, false
}

// entryTitle is the title, else the start of the body, else the type name.
func entryTitle(e core.Entry) string {
	if e.Title != "" {
		return e.Title
	}
	if e.Body != "" {
		return excerpt(e.Body, 100)
	}
	return e.TypeName
}

func excerpt(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max])) + "…"
}

// attribution is "<author> via <token name or web>".
func attribution(e core.Entry) string {
	who := e.AuthorName
	if who == "" {
		who = "a former member"
	}
	return who + " via " + e.CreatedVia
}

// typeIndex maps type keys to types.
func typeIndex(ts []core.EntryType) map[string]*core.EntryType {
	m := make(map[string]*core.EntryType, len(ts))
	for i := range ts {
		m[ts[i].Key] = &ts[i]
	}
	return m
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// inlineSafe reports whether a content type may be displayed in the browser
// instead of downloaded: raster images and PDFs. SVG is excluded because it
// can carry active content.
func inlineSafe(ct string) bool {
	switch strings.ToLower(ct) {
	case "application/pdf", "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "image/bmp":
		return true
	}
	return false
}

func isImage(ct string) bool { return strings.HasPrefix(ct, "image/") && inlineSafe(ct) }

// canEdit reports whether a collection role may change data.
func canEdit(r core.Role) bool { return roleRank(r) >= roleRank(core.RoleEditor) }
