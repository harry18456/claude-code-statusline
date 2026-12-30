package usage

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func unix(t *testing.T, value string) int64 {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return ts.Unix()
}

func TestParseResponseFixtures(t *testing.T) {
	maxReset := unix(t, "2027-01-08T08:59:59Z")
	teamWeek := unix(t, "2027-01-08T09:00:00Z")
	tests := []struct {
		file string
		want limits
	}{
		{"usage-max.json", limits{
			SevenDay: &Window{41, maxReset},
			Scoped:   []ScopedLimit{{"fable", Window{12, maxReset}}},
		}},
		{"usage-team.json", limits{
			FiveHour: &Window{35, unix(t, "2027-01-04T15:00:00Z")},
			SevenDay: &Window{62, teamWeek},
			Scoped:   []ScopedLimit{{"fable", Window{48, teamWeek}}},
		}},
		{"usage-enterprise.json", limits{Spend: &Spend{UsedPercentage: 23, UsedUSD: 112, LimitUSD: 500}}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			got, ok := parseResponse(data)
			if !ok || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parseResponse() = %+v, %v; want %+v", got, ok, tt.want)
			}
		})
	}
}

func TestParseResponseSuccessRule(t *testing.T) {
	tests := []struct {
		body string
		want bool
	}{
		{``, false}, {`not json`, false}, {`[]`, false}, {`null`, false}, {`"x"`, false}, {`{}`, false},
		{`{"other":1}`, false}, {`{"limits":[]} trailing`, false},
		{`{"limits":[]}`, true}, {`{"five_hour":null}`, true}, {`{"seven_day":null}`, true}, {`{"spend":null}`, true},
		{`{"limits":{"kind":"session"}}`, true},
	}
	for _, tt := range tests {
		got, ok := parseResponse([]byte(tt.body))
		if ok != tt.want {
			t.Errorf("parseResponse(%q) ok = %v, want %v", tt.body, ok, tt.want)
		}
		if !reflect.DeepEqual(got, limits{}) {
			t.Errorf("parseResponse(%q) = %+v, want no limits", tt.body, got)
		}
	}
}

func TestParseWindows(t *testing.T) {
	const reset = "2027-01-08T09:00:00Z"
	at := unix(t, reset)
	tests := []struct {
		name string
		body string
		five *Window
		week *Window
	}{
		{name: "limits win over the legacy objects",
			body: `{"limits":[{"kind":"session","percent":10},{"kind":"weekly_all","percent":20}],"five_hour":{"utilization":90},"seven_day":{"utilization":91}}`,
			five: &Window{10, 0}, week: &Window{20, 0}},
		{name: "legacy objects fill missing kinds",
			body: `{"limits":[],"five_hour":{"utilization":90.5,"resets_at":"` + reset + `"},"seven_day":{"utilization":91}}`,
			five: &Window{90.5, at}, week: &Window{91, 0}},
		{name: "legacy objects fill unusable percentages",
			body: `{"limits":[{"kind":"session","percent":"10"},{"kind":"weekly_all"}],"five_hour":{"utilization":90},"seven_day":{"utilization":91}}`,
			five: &Window{90, 0}, week: &Window{91, 0}},
		{name: "legacy utilization must be a number",
			body: `{"five_hour":{"utilization":"90"},"seven_day":{"utilization":null}}`},
		{name: "percent_precise replaces a missing or null percent",
			body: `{"limits":[{"kind":"session","percent_precise":10.4},{"kind":"weekly_all","percent":null,"percent_precise":20.6}]}`,
			five: &Window{10.4, 0}, week: &Window{20.6, 0}},
		{name: "a wrong-typed item is skipped alone",
			body: `{"limits":[7,"x",null,[],{"kind":5,"percent":1},{"kind":"session","percent":10}]}`,
			five: &Window{10, 0}},
		{name: "the first usable item of a kind wins",
			body: `{"limits":[{"kind":"session"},{"kind":"session","percent":11},{"kind":"session","percent":12}]}`,
			five: &Window{11, 0}},
		{name: "unknown kinds are ignored",
			body: `{"limits":[{"kind":"monthly","percent":10}]}`},
		{name: "percentages are clamped",
			body: `{"limits":[{"kind":"session","percent":-3},{"kind":"weekly_all","percent":140}]}`,
			five: &Window{0, 0}, week: &Window{100, 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseResponse([]byte(tt.body))
			want := limits{FiveHour: tt.five, SevenDay: tt.week}
			if !ok || !reflect.DeepEqual(got, want) {
				t.Fatalf("parseResponse() = %+v, %v; want %+v", got, ok, want)
			}
		})
	}
}

func TestParseResetsAt(t *testing.T) {
	at := unix(t, "2027-01-08T08:59:59Z")
	tests := []struct {
		raw  string
		want int64
	}{
		{`"2027-01-08T08:59:59Z"`, at},
		{`"2027-01-08T08:59:59.987654+00:00"`, at},
		{`"2027-01-08T16:59:59+08:00"`, at},
		{`1799398799`, 1799398799},
		{`1799398799.9`, 1799398799},
		{`null`, 0}, {`"soon"`, 0}, {`""`, 0}, {`{}`, 0}, {`true`, 0}, {`-5`, 0}, {`0`, 0}, {`1e300`, 0}, {`1e999`, 0},
		{`"1960-01-01T00:00:00Z"`, 0},
	}
	for _, tt := range tests {
		got, _ := parseResponse([]byte(`{"limits":[{"kind":"session","percent":1,"resets_at":` + tt.raw + `}]}`))
		if got.FiveHour == nil || got.FiveHour.ResetsAt != tt.want {
			t.Errorf("resets_at %s = %+v, want %d", tt.raw, got.FiveHour, tt.want)
		}
	}
}

func TestSanitizeLabel(t *testing.T) {
	tests := []struct{ in, want string }{
		{"fable", "fable"},
		{"Fable", "fable"},
		{"Claude Fable 5.1", "claude-fable-5.1"},
		{"a\tb\nc", "a-b-c"},
		{"\x1b[31mfable\x1b[0m", "31mfable0m"},
		{"fa\u202eble\u200b", "fable"},
		{"模型fable", "fable"},
		{"\u212aite", "ite"}, // Kelvin sign: must not fold to an ASCII k
		{"--._fable_.--", "fable"},
		{strings.Repeat("a", 40), strings.Repeat("a", 16)},
		{"aaaaaaaaaaaaaaa bbb", "aaaaaaaaaaaaaaa"}, // the cut leaves a trailing dash
		{"", ""}, {"模型", ""}, {" - ", ""},
		{"5h", ""}, {"7D", ""}, {"Spend", ""}, {"-spend-", ""},
	}
	for _, tt := range tests {
		if got := sanitizeLabel(tt.in); got != tt.want {
			t.Errorf("sanitizeLabel(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestParseScopedLimits(t *testing.T) {
	scoped := func(label string, pct float64) ScopedLimit {
		return ScopedLimit{Label: label, Window: Window{UsedPercentage: pct}}
	}
	tests := []struct {
		name  string
		items string
		want  []ScopedLimit
	}{
		{"display name replaces a missing key",
			`{"kind":"weekly_scoped","percent":5,"scope":{"model":{"display_name":"Fable X"}}}`,
			[]ScopedLimit{scoped("fable-x", 5)}},
		{"display name replaces a null or empty key",
			`{"kind":"weekly_scoped","percent":5,"scope_key":null,"scope":{"model":{"display_name":"A"}}},` +
				`{"kind":"weekly_scoped","percent":6,"scope_key":"","scope":{"model":{"display_name":"B"}}}`,
			[]ScopedLimit{scoped("a", 5), scoped("b", 6)}},
		{"no usable label",
			`{"kind":"weekly_scoped","percent":5},{"kind":"weekly_scoped","percent":5,"scope":7},` +
				`{"kind":"weekly_scoped","percent":5,"scope_key":"7d"},{"kind":"weekly_scoped","percent":5,"scope_key":"!!"}`,
			nil},
		{"display name does not replace an unusable key",
			`{"kind":"weekly_scoped","percent":5,"scope_key":"!!","scope":{"model":{"display_name":"Fable"}}}`,
			nil},
		{"no usable percentage",
			`{"kind":"weekly_scoped","scope_key":"a"},{"kind":"weekly_scoped","scope_key":"b","percent":1}`,
			[]ScopedLimit{scoped("b", 1)}},
		{"duplicates keep the highest at the first position",
			`{"kind":"weekly_scoped","scope_key":"a","percent":5},{"kind":"weekly_scoped","scope_key":"b","percent":6},` +
				`{"kind":"weekly_scoped","scope_key":"A","percent":9},{"kind":"weekly_scoped","scope_key":"a","percent":2}`,
			[]ScopedLimit{scoped("a", 9), scoped("b", 6)}},
		{"a fifth label is dropped but a late duplicate still counts",
			`{"kind":"weekly_scoped","scope_key":"a","percent":1},{"kind":"weekly_scoped","scope_key":"b","percent":2},` +
				`{"kind":"weekly_scoped","scope_key":"c","percent":3},{"kind":"weekly_scoped","scope_key":"d","percent":4},` +
				`{"kind":"weekly_scoped","scope_key":"e","percent":5},{"kind":"weekly_scoped","scope_key":"a","percent":8}`,
			[]ScopedLimit{scoped("a", 8), scoped("b", 2), scoped("c", 3), scoped("d", 4)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseResponse([]byte(`{"limits":[` + tt.items + `]}`))
			if !ok || !reflect.DeepEqual(got.Scoped, tt.want) {
				t.Fatalf("Scoped = %+v, %v; want %+v", got.Scoped, ok, tt.want)
			}
		})
	}
}

func TestParseSpend(t *testing.T) {
	tests := []struct {
		name  string
		spend string
		want  *Spend
	}{
		{"shown", `{"enabled":true,"limit":{"amount_minor":1},"percent":23,"resets_at":"2027-01-08T09:00:00Z"}`, &Spend{UsedPercentage: 23}},
		{"clamped", `{"enabled":true,"limit":5,"percent":170}`, &Spend{UsedPercentage: 100}},
		{"disabled", `{"enabled":false,"limit":5,"percent":23}`, nil},
		{"enabled missing", `{"limit":5,"percent":23}`, nil},
		{"enabled of another type", `{"enabled":"true","limit":5,"percent":23}`, nil},
		{"limit null", `{"enabled":true,"limit":null,"percent":23}`, nil},
		{"limit missing", `{"enabled":true,"percent":23}`, nil},
		{"percent missing", `{"enabled":true,"limit":5}`, nil},
		{"percent null", `{"enabled":true,"limit":5,"percent":null}`, nil},
		{"percent of another type", `{"enabled":true,"limit":5,"percent":"23"}`, nil},
		{"array", `[]`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseResponse([]byte(`{"spend":` + tt.spend + `}`))
			if !ok || !reflect.DeepEqual(got, limits{Spend: tt.want}) {
				t.Fatalf("parseResponse() = %+v, %v; want spend %+v", got, ok, tt.want)
			}
		})
	}
}

// The amounts are a pair: when one of them is not usable, both are dropped
// and the percentage is all that is left.
func TestParseSpendAmounts(t *testing.T) {
	const (
		used  = `{"amount_minor":11250,"currency":"USD","exponent":2}`
		limit = `{"amount_minor":50000,"currency":"USD","exponent":2}`
	)
	tests := []struct {
		name                string
		used, limit         string
		wantUsed, wantLimit float64
	}{
		{"both in dollars", used, limit, 112.5, 500},
		{"exponent 0", `{"amount_minor":112,"currency":"USD","exponent":0}`, limit, 112, 500},
		{"nothing used", `{"amount_minor":0,"currency":"USD","exponent":2}`, limit, 0, 500},
		{"over the limit", `{"amount_minor":60000,"currency":"USD","exponent":2}`, limit, 600, 500},
		{"limit of one dollar", used, `{"amount_minor":100,"currency":"USD","exponent":2}`, 112.5, 1},

		{"used null", `null`, limit, 0, 0},
		{"used in another currency", `{"amount_minor":11250,"currency":"EUR","exponent":2}`, limit, 0, 0},
		{"limit in another currency", used, `{"amount_minor":50000,"currency":"TWD","exponent":2}`, 0, 0},
		{"currency missing", `{"amount_minor":11250,"exponent":2}`, limit, 0, 0},
		{"amount of another type", `{"amount_minor":"11250","currency":"USD","exponent":2}`, limit, 0, 0},
		{"amount null", `{"amount_minor":null,"currency":"USD","exponent":2}`, limit, 0, 0},
		{"exponent missing", `{"amount_minor":11250,"currency":"USD"}`, limit, 0, 0},
		{"exponent negative", `{"amount_minor":11250,"currency":"USD","exponent":-1}`, limit, 0, 0},
		{"exponent too large", `{"amount_minor":11250,"currency":"USD","exponent":7}`, limit, 0, 0},
		{"exponent not whole", `{"amount_minor":11250,"currency":"USD","exponent":1.5}`, limit, 0, 0},
		{"used negative", `{"amount_minor":-1,"currency":"USD","exponent":2}`, limit, 0, 0},
		{"used too large", `{"amount_minor":1000000000,"currency":"USD","exponent":2}`, limit, 0, 0},
		{"limit too large", used, `{"amount_minor":1e300,"currency":"USD","exponent":2}`, 0, 0},
		{"limit below one dollar", used, `{"amount_minor":99,"currency":"USD","exponent":2}`, 0, 0},
		{"limit is a plain number", used, `500`, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseResponse([]byte(`{"spend":{"enabled":true,"percent":23,"used":` + tt.used + `,"limit":` + tt.limit + `}}`))
			want := limits{Spend: &Spend{UsedPercentage: 23, UsedUSD: tt.wantUsed, LimitUSD: tt.wantLimit}}
			if !ok || !reflect.DeepEqual(got, want) {
				t.Fatalf("spend = %+v, %v; want %+v", got.Spend, ok, want.Spend)
			}
		})
	}
}
