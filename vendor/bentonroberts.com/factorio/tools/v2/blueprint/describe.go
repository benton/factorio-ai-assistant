package blueprint

import (
	"fmt"
	"strings"
)

// signalText renders a name with its quality, omitting normal quality.
func signalText(name, quality string) string {
	if quality == "" || quality == "normal" {
		return name
	}
	return name + "@" + quality
}

func sigText(s *SignalID) string {
	if s == nil {
		return "?"
	}
	return signalText(s.Name, s.Quality)
}

func netText(n *Networks) string {
	if n == nil {
		return ""
	}
	red, green := n.Red == nil || *n.Red, n.Green == nil || *n.Green
	switch {
	case red && !green:
		return "[red]"
	case green && !red:
		return "[green]"
	}
	return ""
}

func condText(c Condition) string {
	cmp := c.Comparator
	if cmp == "" {
		cmp = "<"
	}
	right := "0"
	if c.SecondSignal != nil {
		right = sigText(c.SecondSignal) + netText(c.SecondSignalNetworks)
	} else if c.Constant != nil {
		right = fmt.Sprint(*c.Constant)
	}
	return fmt.Sprintf("%s%s %s %s", sigText(c.FirstSignal), netText(c.FirstSignalNetworks), cmp, right)
}

func deciderText(d *DeciderConditions) string {
	var b strings.Builder
	b.WriteString("decider: ")
	for i, c := range d.Conditions {
		if i > 0 {
			join := c.CompareType
			if join == "" {
				join = "or"
			}
			b.WriteString(" " + join + " ")
		}
		b.WriteString(condText(c))
	}
	outs := make([]string, len(d.Outputs))
	for i, o := range d.Outputs {
		v := "input"
		if o.CopyCountFromInput != nil && !*o.CopyCountFromInput {
			v = "1"
			if o.Constant != nil {
				v = fmt.Sprint(*o.Constant)
			}
		}
		outs[i] = sigText(o.Signal) + netText(o.Networks) + "=" + v
	}
	b.WriteString(" → " + strings.Join(outs, ", "))
	if d.ElseOutputs != nil && len(*d.ElseOutputs) > 0 {
		b.WriteString(fmt.Sprintf(" else %d outputs", len(*d.ElseOutputs)))
	}
	return b.String()
}

func operand(s *SignalID, n *Networks, k *int) string {
	if s != nil {
		return sigText(s) + netText(n)
	}
	if k != nil {
		return fmt.Sprint(*k)
	}
	return "0"
}

func arithmeticText(a *ArithmeticConditions) string {
	op := a.Operation
	if op == "" {
		op = "*"
	}
	return fmt.Sprintf("arithmetic: %s %s %s → %s", operand(a.FirstSignal, a.FirstSignalNetworks, a.FirstConstant),
		op, operand(a.SecondSignal, a.SecondSignalNetworks, a.SecondConstant), sigText(a.OutputSignal))
}

// sectionsText lists the filters of logistic sections: name@quality=count,
// with the source planet, group name and switched-off sections marked.
func sectionsText(l *LogisticSections) string {
	var parts []string
	for _, s := range l.Sections {
		var fs []string
		for _, f := range s.Filters {
			t := fmt.Sprintf("%s=%d", signalText(f.Name, f.Quality), f.Count)
			if f.ImportFrom != "" {
				t += " from " + f.ImportFrom
			}
			fs = append(fs, t)
		}
		if len(fs) == 0 && s.Group == "" {
			continue
		}
		t := strings.Join(fs, ", ")
		if s.Group != "" {
			t = "[" + s.Group + "] " + t
		}
		if s.Active != nil && !*s.Active {
			t += " (off)"
		}
		parts = append(parts, t)
	}
	return strings.Join(parts, "; ")
}

// Describe renders an entity's settings on one line: combinator logic, recipe,
// filters, logistic requests, modules and its enable condition, in that order.
// It returns "" for an entity with no settings.
func Describe(e *Entity) string {
	var parts []string
	cb, _ := e.ControlBehavior()
	if cb != nil {
		switch {
		case cb.Decider != nil:
			parts = append(parts, deciderText(cb.Decider))
		case cb.Arithmetic != nil:
			parts = append(parts, arithmeticText(cb.Arithmetic))
		case cb.Sections != nil:
			if t := sectionsText(cb.Sections); t != "" {
				parts = append(parts, "constant: "+t)
			}
		}
	}
	if r, q := e.Recipe(); r != "" {
		parts = append(parts, "recipe: "+signalText(r, q))
	}
	if fs, mode, _ := e.Filters(); len(fs) > 0 {
		names := make([]string, len(fs))
		for i, f := range fs {
			names[i] = signalText(f.Name, f.Quality)
		}
		label := "filters"
		if mode == "blacklist" {
			label = "filters(blacklist)"
		}
		parts = append(parts, label+": "+strings.Join(names, ", "))
	}
	if e.RequestFilters != nil {
		if t := sectionsText(e.RequestFilters); t != "" {
			parts = append(parts, "requests: "+t)
		}
	}
	if m := e.Modules(); len(m) > 0 {
		parts = append(parts, "modules: "+sortedCounts(m))
	}
	if cb != nil && cb.CircuitCondition != nil &&
		((cb.CircuitEnabled != nil && *cb.CircuitEnabled) || (cb.CircuitConditionEnabled != nil && *cb.CircuitConditionEnabled)) {
		parts = append(parts, "enabled if "+condText(*cb.CircuitCondition))
	}
	return strings.Join(parts, "; ")
}
