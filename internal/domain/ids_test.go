package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestJobID(t *testing.T) {
	tests := []struct {
		name, source, external, want string
	}{
		{"plain", "remotive", "123", "remotive:123"},
		{"lowercased", "Remotive", "AbC-9", "remotive:abc-9"},
		{"empty external", "jobicy", "", "jobicy:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := JobID(tt.source, tt.external); got != tt.want {
				t.Errorf("JobID = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDedupeKey(t *testing.T) {
	tests := []struct {
		name         string
		company, ttl string
		want         string
	}{
		{"plain", "Acme", "Go Developer", "acme|go developer"},
		{"punctuation", "Acme, Inc.", "Go Developer (Remote)!", "acme inc|go developer remote"},
		{"repeated spaces", "  Acme   Corp ", "Go   Developer", "acme corp|go developer"},
		{"case", "ACME", "GO DEVELOPER", "acme|go developer"},
		{"unicode letters", "Łódź Labs", "Entwickler Ü", "łódź labs|entwickler ü"},
		{"empty", "", "", "J1"},
		{"empty company", "", "Go Developer", "J1"},
		{"empty title", "Acme", "", "J1"},
		{"punctuation only company", "!!!", "Go Developer", "J1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DedupeKey(Job{ID: "J1", Company: tt.company, Title: tt.ttl})
			if got != tt.want {
				t.Errorf("DedupeKey = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDedupeKeySameJobTwoPlatforms(t *testing.T) {
	a := Job{Source: "remotive", ExternalID: "1", Company: "Acme, Inc.", Title: "Go Developer"}
	b := Job{Source: "jobicy", ExternalID: "zz", Company: "ACME Inc", Title: "Go  Developer."}
	if DedupeKey(a) != DedupeKey(b) {
		t.Errorf("keys differ: %q vs %q", DedupeKey(a), DedupeKey(b))
	}
}

func TestContentHash(t *testing.T) {
	base := Job{Title: "T", Company: "C", Location: "L", Description: "D"}
	sum := sha256.Sum256([]byte("T\nC\nL\nD"))
	if got, want := ContentHash(base), hex.EncodeToString(sum[:]); got != want {
		t.Errorf("ContentHash = %q, want %q", got, want)
	}
	tests := []struct {
		name   string
		mutate func(*Job)
		same   bool
	}{
		{"title changes", func(j *Job) { j.Title = "T2" }, false},
		{"company changes", func(j *Job) { j.Company = "C2" }, false},
		{"location changes", func(j *Job) { j.Location = "L2" }, false},
		{"description changes", func(j *Job) { j.Description = "D2" }, false},
		{"url ignored", func(j *Job) { j.URL = "http://x" }, true},
		{"tags ignored", func(j *Job) { j.Tags = []string{"a"} }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			other := base
			tt.mutate(&other)
			if same := ContentHash(other) == ContentHash(base); same != tt.same {
				t.Errorf("same = %v, want %v", same, tt.same)
			}
		})
	}
}

func TestProfileHash(t *testing.T) {
	base := Profile{
		Title:          "Dev",
		Skills:         []string{"go", "sql"},
		Locations:      []string{"berlin", "remote"},
		MustHave:       []string{"go"},
		Avoid:          []string{"php"},
		AvoidCompanies: []string{"x", "y"},
	}
	tests := []struct {
		name   string
		mutate func(*Profile)
		same   bool
	}{
		{"identical", func(*Profile) {}, true},
		{"skills reordered", func(p *Profile) { p.Skills = []string{"sql", "go"} }, true},
		{"locations reordered", func(p *Profile) { p.Locations = []string{"remote", "berlin"} }, true},
		{"avoid companies reordered", func(p *Profile) { p.AvoidCompanies = []string{"y", "x"} }, true},
		{"skill added", func(p *Profile) { p.Skills = append([]string{"rust"}, p.Skills...) }, false},
		{"title changed", func(p *Profile) { p.Title = "Lead" }, false},
		{"years changed", func(p *Profile) { p.YearsExperience = 3 }, false},
		{"salary set", func(p *Profile) { p.MinSalary = &Salary{Min: 1} }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			other := base
			other.Skills = append([]string(nil), base.Skills...)
			tt.mutate(&other)
			if same := other.Hash() == base.Hash(); same != tt.same {
				t.Errorf("same = %v, want %v", same, tt.same)
			}
		})
	}
}

func TestProfileHashDoesNotMutate(t *testing.T) {
	p := Profile{Skills: []string{"sql", "go"}}
	_ = p.Hash()
	if p.Skills[0] != "sql" {
		t.Errorf("Skills mutated: %v", p.Skills)
	}
}

func TestProfileHashNilEqualsEmpty(t *testing.T) {
	if (Profile{}).Hash() != (Profile{Skills: []string{}}).Hash() {
		t.Error("nil and empty slices hash differently")
	}
}

func TestProfileHashIsHex(t *testing.T) {
	if got := len((Profile{}).Hash()); got != 64 {
		t.Errorf("hash length = %d, want 64", got)
	}
}

func TestDedupeKeyEmptyCompanyDistinct(t *testing.T) {
	a := Job{ID: "a:1", Title: "Go Developer"}
	b := Job{ID: "b:2", Title: "Go Developer"}
	if DedupeKey(a) == DedupeKey(b) {
		t.Errorf("keys equal: %q", DedupeKey(a))
	}
}
