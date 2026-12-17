package source

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var fixedNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func TestMatchKeywords(t *testing.T) {
	tests := []struct {
		name string
		kw   []string
		job  domain.Job
		want bool
	}{
		{"go not in good", []string{"go"}, domain.Job{Title: "A good job", Description: "very good"}, false},
		{"go in title", []string{"go"}, domain.Job{Title: "Go Developer"}, true},
		{"c++", []string{"c++"}, domain.Job{Title: "Senior C++ Engineer"}, true},
		{"c not c++", []string{"c"}, domain.Job{Title: "C++ Engineer"}, false},
		{"node.js", []string{"node.js"}, domain.Job{Description: "We use Node.js daily"}, true},
		{"dot net", []string{".net"}, domain.Job{Title: "ASP.NET developer"}, true},
		{"tags", []string{"rust"}, domain.Job{Title: "Engineer", Tags: []string{"Rust", "Backend"}}, true},
		{"description", []string{"kubernetes"}, domain.Job{Title: "Engineer", Description: "Experience with Kubernetes"}, true},
		{"any of many", []string{"zig", "go"}, domain.Job{Title: "Go dev"}, true},
		{"none", []string{"zig"}, domain.Job{Title: "Go dev"}, false},
		{"empty list hits all", nil, domain.Job{Title: "Anything"}, true},
		{"phrase", []string{"data engineer"}, domain.Job{Title: "Senior Data Engineer"}, true},
		{"case", []string{"GO"}, domain.Job{Title: "go dev"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Match(domain.Search{Keywords: tt.kw}, tt.job, fixedNow); got != tt.want {
				t.Errorf("Match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMatchRefineRules(t *testing.T) {
	recent := fixedNow.AddDate(0, 0, -3)
	old := fixedNow.AddDate(0, 0, -30)
	tests := []struct {
		name string
		s    domain.Search
		job  domain.Job
		want bool
	}{
		{"exclude title", domain.Search{Exclude: []string{"senior"}}, domain.Job{Title: "Senior Go"}, false},
		{"exclude ignores description", domain.Search{Exclude: []string{"senior"}}, domain.Job{Title: "Go", Description: "senior team"}, true},
		{"remote only full", domain.Search{RemoteOnly: true}, domain.Job{Title: "x", Remote: domain.RemoteFull}, true},
		{"remote only hybrid", domain.Search{RemoteOnly: true}, domain.Job{Title: "x", Remote: domain.RemoteHybrid}, false},
		{"remote only unknown", domain.Search{RemoteOnly: true}, domain.Job{Title: "x"}, false},
		{"location hit", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Location: "Berlin, Germany"}, true},
		{"location miss", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Location: "Paris"}, false},
		{"location miss onsite empty", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Remote: domain.RemoteOnsite}, false},
		{"search wider than job", domain.Search{Locations: []string{"Dublin, Ireland"}}, domain.Job{Title: "x", Location: "Ireland", Remote: domain.RemoteOnsite}, true},
		{"sibling city", domain.Search{Locations: []string{"Dublin, Ireland"}}, domain.Job{Title: "x", Location: "Cork", Remote: domain.RemoteOnsite}, false},
		{"empty job location onsite", domain.Search{Locations: []string{"Dublin, Ireland"}}, domain.Job{Title: "x", Location: "", Remote: domain.RemoteOnsite}, false},
		{"worldwide remote", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Location: "Worldwide", Remote: domain.RemoteFull}, true},
		{"anywhere remote", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Location: "Anywhere in the world", Remote: domain.RemoteFull}, true},
		{"empty location remote", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Remote: domain.RemoteFull}, true},
		{"worldwide but onsite", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Location: "Worldwide", Remote: domain.RemoteOnsite}, false},
		{"restricted remote", domain.Search{Locations: []string{"berlin"}}, domain.Job{Title: "x", Location: "USA Only", Remote: domain.RemoteFull}, false},
		{"age recent", domain.Search{MaxAgeDays: 7}, domain.Job{Title: "x", PostedAt: recent}, true},
		{"age old", domain.Search{MaxAgeDays: 7}, domain.Job{Title: "x", PostedAt: old}, false},
		{"age boundary", domain.Search{MaxAgeDays: 7}, domain.Job{Title: "x", PostedAt: fixedNow.AddDate(0, 0, -7)}, true},
		{"age just over", domain.Search{MaxAgeDays: 7}, domain.Job{Title: "x", PostedAt: fixedNow.AddDate(0, 0, -7).Add(-time.Second)}, false},
		{"zero posted passes", domain.Search{MaxAgeDays: 7}, domain.Job{Title: "x"}, true},
		{"no age limit", domain.Search{}, domain.Job{Title: "x", PostedAt: old}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Match(tt.s, tt.job, fixedNow); got != tt.want {
				t.Errorf("Match = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRefineSkipsKeywords(t *testing.T) {
	s := domain.Search{Keywords: []string{"zig"}}
	j := domain.Job{Title: "Go dev"}
	if !Refine(s, j, fixedNow) {
		t.Error("Refine should ignore keywords")
	}
	if Match(s, j, fixedNow) {
		t.Error("Match should require keywords")
	}
}

func TestClean(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"paragraphs", "<p>Hello</p><p>World</p>", "Hello\n\nWorld"},
		{"br", "a<br>b<br/>c", "a\nb\nc"},
		{"nested lists", "<ul><li>One</li><li>Two<ul><li>Inner</li></ul></li></ul>", "- One\n- Two\n- Inner"},
		{"script dropped", "a<script>var x = '<b>';</script>b", "ab"},
		{"style dropped", "a<style>p{color:red}</style>b", "ab"},
		{"comment dropped", "a<!-- hidden <b> -->b", "ab"},
		{"entities", "Fish &amp; Chips &lt;3 &quot;x&quot;", "Fish & Chips <3 \"x\""},
		{"nbsp", "a&nbsp;&nbsp;b", "a b"},
		{"double escaped", "&lt;p&gt;Hello&lt;/p&gt;&lt;p&gt;World&lt;/p&gt;", "Hello\n\nWorld"},
		{"inline tags removed", "<b>bold</b> and <a href=\"x\">link</a>", "bold and link"},
		{"collapse spaces", "a   \t b\n\n\n\n\nc", "a b\n\nc"},
		{"lone less-than", "1 < 2 and 3 > 2", "1 < 2 and 3 > 2"},
		{"headings", "<h2>Title</h2>text", "Title\ntext"},
		{"empty", "", ""},
		{"uppercase tags", "<P>A</P><SCRIPT>x</SCRIPT>B", "A\nB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Clean(tt.in); got != tt.want {
				t.Errorf("Clean(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCleanCapsRunes(t *testing.T) {
	got := Clean(strings.Repeat("ж", 25000))
	if n := len([]rune(got)); n != 20000 {
		t.Errorf("runes = %d, want 20000", n)
	}
	if !strings.HasPrefix(got, "жжж") {
		t.Errorf("multibyte text broken")
	}
}

func TestRemoteFromText(t *testing.T) {
	tests := []struct {
		name  string
		parts []string
		want  domain.RemoteMode
	}{
		{"remote", []string{"Remote (EU)"}, domain.RemoteFull},
		{"anywhere", []string{"Anywhere"}, domain.RemoteFull},
		{"worldwide", []string{"x", "Worldwide"}, domain.RemoteFull},
		{"work from home", []string{"Work from home"}, domain.RemoteFull},
		{"hybrid wins", []string{"Hybrid remote"}, domain.RemoteHybrid},
		{"unknown", []string{"Berlin"}, domain.RemoteUnknown},
		{"none", nil, domain.RemoteUnknown},
		{"not substring", []string{"Remoteville"}, domain.RemoteUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RemoteFromText(tt.parts...); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseTime(t *testing.T) {
	want := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	tests := []struct {
		name, in string
		layouts  []string
		want     time.Time
	}{
		{"no zone", "2026-12-01T10:30:00", []string{"2006-01-02T15:04:05"}, want},
		{"with zone", "2026-12-01T12:30:00+02:00", []string{time.RFC3339}, want},
		{"second layout", "2026-12-01 10:30:00", []string{time.RFC3339, "2006-01-02 15:04:05"}, want},
		{"empty", "", []string{time.RFC3339}, time.Time{}},
		{"no fit", "yesterday", []string{time.RFC3339}, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseTime(tt.in, tt.layouts...)
			if !got.Equal(tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			if !got.IsZero() && got.Location() != time.UTC {
				t.Errorf("location = %v", got.Location())
			}
		})
	}
}

func TestQueries(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"trims and caps", []string{" a ", "", "b", "c", "d"}, []string{"a", "b", "c"}},
		{"none", nil, []string{""}},
		{"blank only", []string{" ", ""}, []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Queries(tt.in, MaxQueries); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUnique(t *testing.T) {
	in := []domain.Job{{ID: "a", Title: "1"}, {ID: "b"}, {ID: "a", Title: "2"}, {ID: "c"}}
	got := Unique(in)
	if len(got) != 3 || got[0].Title != "1" || got[1].ID != "b" || got[2].ID != "c" {
		t.Errorf("got %+v", got)
	}
}

func TestFlexInt(t *testing.T) {
	tests := []struct {
		in   string
		want FlexInt
	}{
		{`85000`, 85000},
		{`"85000"`, 85000},
		{`85000.5`, 85000},
		{`""`, 0},
		{`null`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			var got FlexInt
			if err := json.Unmarshal([]byte(tt.in), &got); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
	var bad FlexInt
	if err := json.Unmarshal([]byte(`"abc"`), &bad); err == nil {
		t.Error("want error for non numeric string")
	}
}

func TestFlexString(t *testing.T) {
	tests := []struct {
		in   string
		want FlexString
	}{
		{`"abc"`, "abc"},
		{`1234567890123456789`, "1234567890123456789"},
		{`42`, "42"},
		{`null`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			var got FlexString
			if err := json.Unmarshal([]byte(tt.in), &got); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFlexInSruct(t *testing.T) {
	var v struct {
		A FlexInt    `json:"a"`
		B FlexString `json:"b"`
	}
	if err := json.Unmarshal([]byte(`{"a":"7","b":9007199254740993}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != 7 || v.B != "9007199254740993" {
		t.Errorf("got %+v", v)
	}
}

func TestFlexList(t *testing.T) {
	tests := []struct {
		in   string
		want FlexList
	}{
		{`["a","b"]`, FlexList{"a", "b"}},
		{`"a"`, FlexList{"a"}},
		{`null`, nil},
		{`[]`, FlexList{}},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			var got FlexList
			if err := json.Unmarshal([]byte(tt.in), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
	var bad FlexList
	if err := json.Unmarshal([]byte(`42`), &bad); err == nil {
		t.Error("want error for number")
	}
}

func TestSalaryPeriod(t *testing.T) {
	for in, want := range map[string]string{"annual": "year", "yearly": "year", "": "year", "Hourly": "hour", "monthly": "month", "weekly": "week", "daily": "day"} {
		if got := SalaryPeriod(in); got != want {
			t.Errorf("SalaryPeriod(%q) = %q, want %q", in, got, want)
		}
	}
}
