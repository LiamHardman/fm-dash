package main

import (
	"math"
	"strconv"
	"strings"
	"sync"
)

// What a free agent is likely to ask for. The save has no wage for most of them, so it is worked
// out from the wages of everyone under contract in the same Dataset: by ability and age, and by
// how well the club that would sign them pays. How it was tested is in docs/WAGE_ESTIMATES.md.

const (
	wageFactors       = 8   // of wageFactorsOf
	wageFitMinPlayers = 300 // fewer say too little
	wageFitMinWage    = 20  // less is a youth or amateur contract
	// clubWagePrior is how many average players each club's wage level is mixed with, so that one
	// or two contracts do not set it.
	clubWagePrior = 3
	wageMinAge    = 16
	wageMaxAge    = 38
	wageMinCA     = 1
	wageMaxCA     = 200
)

// wageFactorsOf is what the logarithm of a wage is linear in.
func wageFactorsOf(ca, age int, keeper bool) [wageFactors]float64 {
	c := float64(ca) / 100
	a := float64(min(max(age, wageMinAge), wageMaxAge)) / 10
	f := [wageFactors]float64{1, c, c * c, c * c * c, a, a * a, max(0, a-3.1)}
	if keeper {
		f[7] = 1
	}
	return f
}

type clubKey struct{ club, division string }

// wageModel is what one Dataset's contracts say about wages.
type wageModel struct {
	weights      [wageFactors]float64
	clubs        map[clubKey]float64 // how far a club is above the average, as a logarithm
	minCA, maxCA int                 // where the curve is used; abilities beyond count as these
}

// fitWageModel returns nil when too few players have a wage. It compares players within their
// club, so that good players being at rich clubs does not count twice.
func fitWageModel(players []Player) *wageModel {
	type sums struct {
		n, wage float64
		factors [wageFactors]float64
	}
	clubs := map[clubKey]*sums{}
	var all sums
	var products [wageFactors][wageFactors]float64
	var byWage [wageFactors]float64
	maxCA := 0
	for i := range players {
		p := &players[i]
		ca, age := p.CA(), ageOf(p)
		// A player on loan has the wage of the parent club.
		if p.WageAmount < wageFitMinWage || ca <= 0 || age <= 0 || hasNoClub(p) || p.ParentClub() != "" {
			continue
		}
		key := clubKey{p.Club(), p.Division()}
		club := clubs[key]
		if club == nil {
			club = &sums{}
			clubs[key] = club
		}
		x, y := wageFactorsOf(ca, age, isGoalkeeper(p)), math.Log(float64(p.WageAmount))
		for _, s := range []*sums{club, &all} {
			s.n++
			s.wage += y
			for j := range x {
				s.factors[j] += x[j]
			}
		}
		for j := range x {
			byWage[j] += x[j] * y
			for k := range x {
				products[j][k] += x[j] * x[k]
			}
		}
		maxCA = max(maxCA, ca)
	}
	if all.n < wageFitMinPlayers {
		return nil
	}
	for _, c := range clubs {
		for j := range c.factors {
			byWage[j] -= c.factors[j] * c.wage / c.n
			for k := range c.factors {
				products[j][k] -= c.factors[j] * c.factors[k] / c.n
			}
		}
	}

	m := &wageModel{clubs: make(map[clubKey]float64, len(clubs)), minCA: wageMinCA, maxCA: min(maxCA, wageMaxCA)}
	m.weights = solveWeights(products, byWage)
	levelOf := func(s *sums) float64 {
		level := s.wage
		for j := 1; j < wageFactors; j++ {
			level -= m.weights[j] * s.factors[j]
		}
		return level / s.n
	}
	m.weights[0] = levelOf(&all)
	for key, c := range clubs {
		m.clubs[key] = (levelOf(c) - m.weights[0]) * c.n / (c.n + clubWagePrior)
	}
	// The curve can turn up again for the weakest players: from its lowest point down it is flat.
	lowest := math.Inf(1)
	for ca := m.minCA; ca <= m.maxCA/2; ca++ {
		if v := m.logWage(ca, 25, false); v <= lowest {
			lowest, m.minCA = v, ca
		}
	}
	return m
}

// solveWeights solves the least squares of all factors but the constant one, which cancels out
// within a club. A little is added to the diagonal for factors that never vary.
func solveWeights(a [wageFactors][wageFactors]float64, b [wageFactors]float64) [wageFactors]float64 {
	for i := 1; i < wageFactors; i++ {
		a[i][i] += 1e-3
	}
	for i := 1; i < wageFactors; i++ {
		for j := i + 1; j < wageFactors; j++ {
			by := a[j][i] / a[i][i]
			for k := i; k < wageFactors; k++ {
				a[j][k] -= by * a[i][k]
			}
			b[j] -= by * b[i]
		}
	}
	var x [wageFactors]float64
	for i := wageFactors - 1; i > 0; i-- {
		x[i] = b[i]
		for k := i + 1; k < wageFactors; k++ {
			x[i] -= a[i][k] * x[k]
		}
		x[i] /= a[i][i]
	}
	return x
}

func (m *wageModel) logWage(ca, age int, keeper bool) float64 {
	sum := 0.0
	for j, f := range wageFactorsOf(ca, age, keeper) {
		sum += f * m.weights[j]
	}
	return sum
}

// clubLevel is 0, the average, for an unknown club. Without a division the name decides.
func (m *wageModel) clubLevel(club, division string) float64 {
	if level, ok := m.clubs[clubKey{club, division}]; ok || club == "" {
		return level
	}
	level, found := 0.0, false
	for key, v := range m.clubs {
		if key.club == club && (!found || v > level) {
			level, found = v, true
		}
	}
	return level
}

// playerWages gives wages as one club would see them. Its zero value knows no estimates.
type playerWages struct {
	model *wageModel
	level float64
}

// wagesFor pitches the estimates at what a club pays; an empty club is an average one.
func (ds *Dataset) wagesFor(club, division string) playerWages {
	if ds.wageModel == nil {
		return playerWages{}
	}
	m := ds.wageModel()
	if m == nil {
		return playerWages{}
	}
	return playerWages{model: m, level: m.clubLevel(club, division)}
}

func lazyWageModel(players []Player) func() *wageModel {
	return sync.OnceValue(func() *wageModel { return fitWageModel(players) })
}

// of is the player's wage, or for a free agent without one what they are likely to ask for.
// 0 is unknown.
func (w playerWages) of(p *Player) (wage int64, isEstimate bool) {
	if p.WageAmount > 0 || w.model == nil || !hasNoClub(p) {
		return p.WageAmount, false
	}
	ca, age := p.CA(), ageOf(p)
	if ca <= 0 || age <= 0 {
		return 0, false
	}
	ca = min(max(ca, w.model.minCA), w.model.maxCA)
	return roundEstimate(math.Exp(w.model.logWage(ca, age, isGoalkeeper(p)) + w.level)), true
}

// roundEstimate keeps two digits: more would look exact.
func roundEstimate(v float64) int64 {
	if v < 10 {
		return 10
	}
	step := math.Pow(10, math.Floor(math.Log10(v))-1)
	return int64(math.Round(v/step) * step)
}

// show puts an estimate in the wage of a row that is sent, with a text that starts with "~".
func (w playerWages) show(row *Player, currency string) {
	wage, isEstimate := w.of(row)
	if !isEstimate {
		return
	}
	row.WageAmount = wage
	row.SetWage("~" + currency + shortAmount(wage) + " p/w")
}

// shortAmount is 1200000 as "1.2M" and 1200 as "1.2K".
func shortAmount(v int64) string {
	unit, suffix := 1.0, ""
	switch {
	case v >= 1e6:
		unit, suffix = 1e6, "M"
	case v >= 1e3:
		unit, suffix = 1e3, "K"
	}
	return strings.TrimSuffix(strconv.FormatFloat(float64(v)/unit, 'f', 1, 64), ".0") + suffix
}
