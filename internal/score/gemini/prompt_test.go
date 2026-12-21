package gemini

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var update = flag.Bool("update", false, "rewrite golden files")

func sampleProfile() domain.Profile {
	return domain.Profile{
		Title:           "Backend engineer",
		Summary:         "Builds Go services.",
		Skills:          []string{"Go", "PostgreSQL", "Docker"},
		YearsExperience: 6,
		Locations:       []string{"Dublin"},
		RemoteOK:        true,
		MinSalary:       &domain.Salary{Min: 70000, Currency: "EUR", Period: "year"},
		MustHave:        []string{"Go"},
		Avoid:           []string{"intern"},
		AvoidCompanies:  []string{"Evil Corp"},
	}
}

func sampleJob() domain.Job {
	return domain.Job{
		ID:          "remotive:1",
		Title:       "Platform Engineer",
		Company:     "Acme",
		Location:    "Dublin, Ireland",
		Remote:      domain.RemoteHybrid,
		Tags:        []string{"go", "kubernetes"},
		Description: "Run Go services on Kubernetes.",
	}
}

func TestBuildRequestGolden(t *testing.T) {
	body, err := buildRequest(sampleProfile(), sampleJob())
	if err != nil {
		t.Fatal(err)
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "  "); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "request.golden.json")
	if *update {
		if err := os.WriteFile(golden, pretty.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), pretty.Bytes()) {
		t.Fatalf("request body differs from %s; rerun with -update if intended and bump PromptVersion\n%s", golden, pretty.String())
	}
}

func TestBuildRequestLeavesOutPrivateFilters(t *testing.T) {
	body, err := buildRequest(sampleProfile(), sampleJob())
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"Evil Corp", "intern"} {
		if strings.Contains(string(body), private) {
			t.Fatalf("request contains %q", private)
		}
	}
}

func TestBuildRequestCapsDescription(t *testing.T) {
	j := sampleJob()
	j.Description = strings.Repeat("é", maxDescriptionRunes+500)
	body, err := buildRequest(domain.Profile{}, j)
	if err != nil {
		t.Fatal(err)
	}
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatal(err)
	}
	var turn struct {
		Job promptJob `json:"job"`
	}
	if err := json.Unmarshal([]byte(req.Contents[0].Parts[0].Text), &turn); err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(turn.Job.Description); n != maxDescriptionRunes {
		t.Fatalf("description runes = %d, want %d", n, maxDescriptionRunes)
	}
}

func TestSystemInstructionIsStable(t *testing.T) {
	a, errA := buildRequest(sampleProfile(), sampleJob())
	b, errB := buildRequest(domain.Profile{Skills: []string{"Rust"}}, domain.Job{Title: "x"})
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	var ra, rb request
	if err := json.Unmarshal(a, &ra); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &rb); err != nil {
		t.Fatal(err)
	}
	if ra.SystemInstruction.Parts[0].Text != rb.SystemInstruction.Parts[0].Text {
		t.Fatal("system instruction depends on input")
	}
}
