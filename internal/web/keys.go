package web

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
)

const (
	geminiKeyEnv = "GEMINI_API_KEY"
	geminiKeyURL = "https://aistudio.google.com/apikey"
)

var (
	errKeysNotSaved = errors.New("the keys could not be saved, see jobradar.log")
	errNoKeys       = errors.New("paste at least one key")
	keyShape        = regexp.MustCompile(`^[A-Za-z0-9._~+/=:-]{4,512}$`)
)

type keyField struct {
	Env   string
	Label string
}

type keyGroup struct {
	Name   string
	What   string
	URL    string
	Fields []keyField
	Set    bool
}

var keyGroups = []keyGroup{
	{Name: "Gemini", URL: geminiKeyURL, What: "Scores every job from 0 to 100 against your profile. Adding billing to the key's Cloud project ends the free tier.", Fields: []keyField{{geminiKeyEnv, "API key"}}},
	{Name: "Adzuna", URL: "https://developer.adzuna.com", What: "Extra source with keyword and location search. About 250 calls a day.", Fields: []keyField{{"ADZUNA_APP_ID", "App ID"}, {"ADZUNA_APP_KEY", "App key"}}},
	{Name: "Jooble", URL: "https://jooble.org/api/about", What: "Extra source with keyword and location search.", Fields: []keyField{{"JOOBLE_API_KEY", "API key"}}},
}

func (s *Server) keys() []keyGroup {
	groups := slices.Clone(keyGroups)
	for i, g := range groups {
		groups[i].Set = !slices.ContainsFunc(g.Fields, func(f keyField) bool {
			if f.Env == geminiKeyEnv {
				return s.d.ScoringOff()
			}
			return os.Getenv(f.Env) == ""
		})
	}
	return groups
}

func (s *Server) storeKeys(r *http.Request) (int, error) {
	found := map[string]string{}
	var errs []error
	for _, g := range keyGroups {
		var given, missing int
		for _, f := range g.Fields {
			v := strings.TrimSpace(r.FormValue(f.Env))
			switch {
			case v == "":
				if os.Getenv(f.Env) == "" {
					missing++
				}
			case keyShape.MatchString(v):
				found[f.Env] = v
				given++
			default:
				errs = append(errs, fmt.Errorf("%s %s does not look like a key, paste it again", g.Name, f.Label))
			}
		}
		if given > 0 && missing > 0 {
			errs = append(errs, fmt.Errorf("%s needs all its keys, paste them together", g.Name))
		}
	}
	if err := errors.Join(errs...); err != nil || len(found) == 0 {
		return 0, err
	}
	if err := s.d.SaveKeys(found); err != nil {
		s.d.Log.Error("save keys", "err", err)
		return 0, errKeysNotSaved
	}
	return len(found), nil
}

func (s *Server) saveKeys(w http.ResponseWriter, r *http.Request) {
	n, err := s.storeKeys(r)
	if err == nil && n == 0 {
		err = errNoKeys
	}
	if err == nil {
		http.Redirect(w, r, "/settings?saved=keys", http.StatusSeeOther)
		return
	}
	st, serr := s.d.Store.GetSettings(r.Context())
	if serr != nil {
		s.fail(w, serr)
		return
	}
	s.renderSettings(w, r, http.StatusBadRequest, settingsView{formView: formView[settingsForm]{Value: newSettingsForm(st)}, KeyErr: err.Error()})
}
