package analysis

import (
	"math"
	"time"
)

// daysBetween returns whole calendar days from a to b (b - a).
func daysBetween(a, b string) int {
	ta, errA := time.Parse(dateLayout, a)
	tb, errB := time.Parse(dateLayout, b)
	if errA != nil || errB != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// linearFit computes the least-squares slope and intercept.
func linearFit(xs, ys []float64) (slope, intercept float64, ok bool) {
	if len(xs) != len(ys) || len(xs) < 2 {
		return 0, 0, false
	}
	var sumX, sumY float64
	for i := range xs {
		sumX += xs[i]
		sumY += ys[i]
	}
	n := float64(len(xs))
	meanX, meanY := sumX/n, sumY/n
	var num, den float64
	for i := range xs {
		dx := xs[i] - meanX
		num += dx * (ys[i] - meanY)
		den += dx * dx
	}
	if den == 0 {
		return 0, 0, false
	}
	slope = num / den
	intercept = meanY - slope*meanX
	return slope, intercept, true
}

func trendDirection(slope, threshold float64) string {
	if slope > threshold {
		return "up"
	}
	if slope < -threshold {
		return "down"
	}
	return "flat"
}

// dailyTrend fits a trend over dated values (one value per date, dates sorted)
// and projects the next `horizon` days, clamped to [lo, hi].
func dailyTrend(dates []string, values []float64, horizon int, lo, hi, directionThreshold float64) (slopePerWeek float64, direction string, forecast []ForecastPoint) {
	direction = "flat"
	forecast = []ForecastPoint{}
	if len(dates) != len(values) || len(dates) < 3 {
		return 0, direction, forecast
	}
	base, err := time.Parse(dateLayout, dates[0])
	if err != nil {
		return 0, direction, forecast
	}
	xs := make([]float64, len(dates))
	for i, d := range dates {
		t, err := time.Parse(dateLayout, d)
		if err != nil {
			return 0, direction, forecast
		}
		xs[i] = math.Round(t.Sub(base).Hours() / 24)
	}
	slope, intercept, ok := linearFit(xs, values)
	if !ok {
		return 0, direction, forecast
	}
	slopePerWeek = round2(slope * 7)
	direction = trendDirection(slopePerWeek, directionThreshold)
	last := xs[len(xs)-1]
	for i := 1; i <= horizon; i++ {
		x := last + float64(i)
		v := intercept + slope*x
		forecast = append(forecast, ForecastPoint{
			Date:  addDays(dates[len(dates)-1], i),
			Value: round2(clampFloat(v, lo, hi)),
		})
	}
	return slopePerWeek, direction, forecast
}

// weeklyTrend fits a trend over weekly rate values (0-100) and projects the
// next `horizon` weeks.
func weeklyTrend(weekStarts []string, rates []float64, horizon int) (slopePerWeek float64, forecast []ForecastPoint) {
	forecast = []ForecastPoint{}
	if len(weekStarts) != len(rates) || len(weekStarts) < 3 {
		return 0, forecast
	}
	xs := make([]float64, len(weekStarts))
	for i := range weekStarts {
		xs[i] = float64(i)
	}
	slope, intercept, ok := linearFit(xs, rates)
	if !ok {
		return 0, forecast
	}
	slopePerWeek = round2(slope)
	last := weekStarts[len(weekStarts)-1]
	for i := 1; i <= horizon; i++ {
		v := intercept + slope*float64(len(rates)-1+i)
		forecast = append(forecast, ForecastPoint{
			Date:  addDays(last, 7*i),
			Value: round2(clampFloat(v, 0, 100)),
		})
	}
	return slopePerWeek, forecast
}

// pearson returns the Pearson correlation coefficient for paired samples.
func pearson(xs, ys []float64) (float64, bool) {
	if len(xs) != len(ys) || len(xs) < 3 {
		return 0, false
	}
	n := float64(len(xs))
	var sumX, sumY float64
	for i := range xs {
		sumX += xs[i]
		sumY += ys[i]
	}
	meanX, meanY := sumX/n, sumY/n
	var num, denX, denY float64
	for i := range xs {
		dx := xs[i] - meanX
		dy := ys[i] - meanY
		num += dx * dy
		denX += dx * dx
		denY += dy * dy
	}
	if denX == 0 || denY == 0 {
		return 0, false
	}
	r := num / math.Sqrt(denX*denY)
	if math.IsNaN(r) || math.IsInf(r, 0) {
		return 0, false
	}
	return clampFloat(r, -1, 1), true
}

func correlationStrength(r float64) string {
	abs := math.Abs(r)
	switch {
	case abs >= 0.7:
		return "strong"
	case abs >= 0.4:
		return "moderate"
	case abs >= 0.2:
		return "weak"
	default:
		return "none"
	}
}
