package audit

import "math"

// Category weights in the overall score. Security dominates on purpose.
var categoryWeight = map[Category]float64{Security: 0.5, AISetup: 0.25, Quality: 0.25}

// checkCap bounds what one check can cost, as a multiple of its severity
// weight, so a hundred copies of one issue do not hide every other signal.
const checkCap = 2

// Score is the audit score: 0-100 overall and per category.
type Score struct {
	Overall    int              `json:"overall"`
	Categories map[Category]int `json:"categories"`
}

// ComputeScore scores findings. Each category starts at 100 and loses
// severity weight × confidence per finding, capped per check; experimental
// findings do not count. Overall is the weighted mean of the categories.
func ComputeScore(fs []Finding) Score {
	perCheck := map[string]float64{}
	capOf := map[string]float64{}
	catOf := map[string]Category{}
	for _, f := range fs {
		if f.Experimental {
			continue
		}
		perCheck[f.CheckID] += f.Severity.Weight() * f.Confidence
		capOf[f.CheckID] = math.Max(capOf[f.CheckID], f.Severity.Weight()*checkCap)
		catOf[f.CheckID] = f.Category
	}
	penalty := map[Category]float64{}
	for id, p := range perCheck {
		penalty[catOf[id]] += math.Min(p, capOf[id])
	}
	s := Score{Categories: map[Category]int{}}
	var overall float64
	for _, c := range Categories {
		v := math.Max(0, 100-penalty[c])
		s.Categories[c] = int(math.Round(v))
		overall += v * categoryWeight[c]
	}
	s.Overall = int(math.Round(overall))
	return s
}
