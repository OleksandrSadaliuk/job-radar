package gemini

import (
	"encoding/json"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	PromptVersion       = "p3-v1"
	maxDescriptionRunes = 6000
	maxOutputTokens     = 1024
	thinkingLevel       = "MINIMAL"
)

const systemInstruction = `You rate how well one job fits one candidate.
The candidate profile is the only source of facts about the candidate. Never assume a skill or experience it does not state.
matched: only skills from the profile skills list that the job asks for.
missing: what the job asks for that the profile does not state.
reasons: at most 3 short sentences.
score: 0 to 100. verdict: strong for 80 or more, maybe for 50 to 79, skip below 50.`

const responseSchema = `{"type":"object","properties":{` +
	`"score":{"type":"integer","minimum":0,"maximum":100},` +
	`"verdict":{"type":"string","enum":["strong","maybe","skip"]},` +
	`"reasons":{"type":"array","items":{"type":"string"},"maxItems":3},` +
	`"matched":{"type":"array","items":{"type":"string"}},` +
	`"missing":{"type":"array","items":{"type":"string"}}},` +
	`"required":["score","verdict","reasons","matched","missing"]}`

type request struct {
	SystemInstruction content          `json:"systemInstruction"`
	Contents          []content        `json:"contents"`
	GenerationConfig  generationConfig `json:"generationConfig"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

type part struct {
	Text string `json:"text"`
}

type generationConfig struct {
	ResponseMimeType   string          `json:"responseMimeType"`
	ResponseJSONSchema json.RawMessage `json:"responseJsonSchema"`
	MaxOutputTokens    int             `json:"maxOutputTokens"`
	ThinkingConfig     thinkingConfig  `json:"thinkingConfig"`
}

type thinkingConfig struct {
	ThinkingLevel string `json:"thinkingLevel"`
}

type promptSalary struct {
	Min      int    `json:"min,omitempty"`
	Max      int    `json:"max,omitempty"`
	Currency string `json:"currency,omitempty"`
	Period   string `json:"period,omitempty"`
}

type promptProfile struct {
	Title           string        `json:"title,omitempty"`
	Summary         string        `json:"summary,omitempty"`
	Skills          []string      `json:"skills"`
	YearsExperience int           `json:"yearsExperience,omitempty"`
	Locations       []string      `json:"locations,omitempty"`
	RemoteOK        bool          `json:"remoteOk"`
	MinSalary       *promptSalary `json:"minSalary,omitempty"`
	MustHave        []string      `json:"mustHave,omitempty"`
}

type promptJob struct {
	Title       string        `json:"title"`
	Company     string        `json:"company,omitempty"`
	Location    string        `json:"location,omitempty"`
	Remote      string        `json:"remote,omitempty"`
	Salary      *promptSalary `json:"salary,omitempty"`
	Tags        []string      `json:"tags,omitempty"`
	Description string        `json:"description"`
}

func buildRequest(p domain.Profile, j domain.Job) ([]byte, error) {
	turn, err := json.Marshal(struct {
		Profile promptProfile `json:"profile"`
		Job     promptJob     `json:"job"`
	}{
		Profile: promptProfile{
			Title:           p.Title,
			Summary:         p.Summary,
			Skills:          nonNil(p.Skills),
			YearsExperience: p.YearsExperience,
			Locations:       p.Locations,
			RemoteOK:        p.RemoteOK,
			MinSalary:       salary(p.MinSalary),
			MustHave:        p.MustHave,
		},
		Job: promptJob{
			Title:       j.Title,
			Company:     j.Company,
			Location:    j.Location,
			Remote:      string(j.Remote),
			Salary:      salary(j.Salary),
			Tags:        j.Tags,
			Description: capRunes(j.Description, maxDescriptionRunes),
		},
	})
	if err != nil {
		return nil, err
	}
	return json.Marshal(request{
		SystemInstruction: content{Parts: []part{{Text: systemInstruction}}},
		Contents:          []content{{Role: "user", Parts: []part{{Text: string(turn)}}}},
		GenerationConfig: generationConfig{
			ResponseMimeType:   "application/json",
			ResponseJSONSchema: json.RawMessage(responseSchema),
			MaxOutputTokens:    maxOutputTokens,
			ThinkingConfig:     thinkingConfig{ThinkingLevel: thinkingLevel},
		},
	})
}

func salary(s *domain.Salary) *promptSalary {
	if s == nil {
		return nil
	}
	return &promptSalary{Min: s.Min, Max: s.Max, Currency: s.Currency, Period: s.Period}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func capRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
