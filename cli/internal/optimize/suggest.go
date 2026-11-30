package optimize

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Suggestion tells the user that an optimization pass is worth running, on
// which areas, and why. Other commands (audit, /seniorkit:audit,
// /seniorkit:deploy) show it so the user hears about /seniorkit:optimize when
// the project has something to gain, without running it.
type Suggestion struct {
	// Leads is the number of signals in all areas.
	Leads int         `json:"leads"`
	Areas []AreaLeads `json:"areas"`
	// Top are a few leads to show as examples, the busiest area first.
	Top []Lead `json:"top"`
	// Scope is the argument to pass: the areas with leads, or empty for all.
	Scope string `json:"scope"`
	// Command and Codex are what the user types in Claude Code and in Codex.
	Command string `json:"command"`
	Codex   string `json:"codexCommand"`
}

// AreaLeads counts the leads in one area.
type AreaLeads struct {
	Area  Area `json:"area"`
	Leads int  `json:"leads"`
}

// Lead is one signal and its area.
type Lead struct {
	Area Area `json:"area"`
	Signal
}

// maxTop is how many example leads a suggestion shows.
const maxTop = 3

// Suggest turns a report of every area (Analyze with no scope) into a
// suggestion, or nil when there are no leads: a clean project is not nagged.
func Suggest(r *Report) *Suggestion {
	s := &Suggestion{Areas: []AreaLeads{}, Top: []Lead{}}
	var withLeads []AreaReport
	for _, a := range r.Areas {
		n := len(a.Signals) + a.More
		if n == 0 {
			continue
		}
		s.Leads += n
		s.Areas = append(s.Areas, AreaLeads{Area: a.Area, Leads: n})
		withLeads = append(withLeads, a)
	}
	if s.Leads == 0 {
		return nil
	}
	// Busiest first; ties keep the order of Areas.
	slices.SortStableFunc(s.Areas, func(a, b AreaLeads) int { return cmp.Compare(b.Leads, a.Leads) })
	slices.SortStableFunc(withLeads, func(a, b AreaReport) int {
		return cmp.Compare(len(b.Signals)+b.More, len(a.Signals)+a.More)
	})
	// One example per area first, so the examples show the spread.
	for i := 0; len(s.Top) < maxTop; i++ {
		added := false
		for _, a := range withLeads {
			if i < len(a.Signals) && len(s.Top) < maxTop {
				s.Top = append(s.Top, Lead{Area: a.Area, Signal: a.Signals[i]})
				added = true
			}
		}
		if !added {
			break
		}
	}
	// Name the areas unless that is nearly all of them anyway.
	if len(s.Areas) < 4 {
		names := make([]string, len(s.Areas))
		for i, a := range s.Areas {
			names[i] = string(a.Area)
		}
		s.Scope = strings.Join(names, ",")
	}
	s.Command = strings.TrimSpace("/seniorkit:optimize " + s.Scope)
	s.Codex = strings.TrimSpace("$seniorkit-optimize " + s.Scope)
	return s
}

// Write prints the suggestion in a few lines, or nothing when s is nil.
func (s *Suggestion) Write(w io.Writer) {
	if s == nil {
		return
	}
	parts := make([]string, len(s.Areas))
	for i, a := range s.Areas {
		parts[i] = fmt.Sprintf("%s (%d)", a.Area, a.Leads)
	}
	noun := "leads"
	if s.Leads == 1 {
		noun = "lead"
	}
	fmt.Fprintf(w, "Optimization: %d %s worth a look in %s.\n", s.Leads, noun, strings.Join(parts, ", "))
	for _, l := range s.Top {
		loc := l.File
		if l.Line > 0 {
			loc = fmt.Sprintf("%s:%d", l.File, l.Line)
		}
		fmt.Fprintf(w, "  - %s: %s\n", loc, l.Detail)
	}
	fmt.Fprintf(w, "Run %s (Codex: %s) to confirm and fix them, measured before and after; add \"plan\" to only see the plan.\n", s.Command, s.Codex)
}
