package web

import (
	"math"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	scopeCentre = 150
	scopeEdge   = 136
	goldenAngle = 2.4
)

type spot struct {
	X, Y   int
	Source string
	ID     string
	Label  string
	Ready  bool
}

func at(radius, angle float64) (x, y int) {
	return scopeCentre + int(math.Round(radius*math.Cos(angle))), scopeCentre + int(math.Round(radius*math.Sin(angle)))
}

func blips(jobs []domain.JobView) []spot {
	var out []spot
	for i, j := range jobs {
		if j.Score == nil || isPrefilter(j.Score) {
			continue
		}
		x, y := at(min(6+1.75*float64(100-j.Score.Value), scopeEdge), float64(i)*goldenAngle)
		out = append(out, spot{X: x, Y: y, Source: j.Job.Source, ID: j.Job.ID, Label: j.Job.Title})
	}
	return out
}

func spots(rows []sourceRow) []spot {
	out := make([]spot, 0, len(rows))
	for i, row := range rows {
		x, y := at(106, 2*math.Pi*float64(i)/float64(len(rows))-math.Pi/2)
		out = append(out, spot{X: x, Y: y, Source: row.Name, Ready: row.Disabled == ""})
	}
	return out
}

func ready(rows []sourceRow) int {
	n := 0
	for _, row := range rows {
		if row.Disabled == "" {
			n++
		}
	}
	return n
}
