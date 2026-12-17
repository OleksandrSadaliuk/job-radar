package domain

func VerdictFor(value int) Verdict {
	switch {
	case value >= 80:
		return VerdictStrong
	case value >= 50:
		return VerdictMaybe
	default:
		return VerdictSkip
	}
}
