package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

func JobID(source, externalID string) string {
	return strings.ToLower(source + ":" + externalID)
}

func DedupeKey(j Job) string {
	company, title := normalizeWords(j.Company), normalizeWords(j.Title)
	if company == "" || title == "" {
		return j.ID
	}
	return company + "|" + title
}

func normalizeWords(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.Join(words, " ")
}

func ContentHash(j Job) string {
	return sha256Hex(strings.Join([]string{j.Title, j.Company, j.Location, j.Description}, "\n"))
}

func (p Profile) Hash() string {
	p.Skills = sortedCopy(p.Skills)
	p.Locations = sortedCopy(p.Locations)
	p.MustHave = sortedCopy(p.MustHave)
	p.Avoid = sortedCopy(p.Avoid)
	p.AvoidCompanies = sortedCopy(p.AvoidCompanies)
	encoded, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return sha256Hex(string(encoded))
}

func sortedCopy(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	slices.Sort(out)
	return out
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
