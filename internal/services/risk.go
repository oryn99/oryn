package services

// CompositeRiskScore aggregates signals from KYC, AML, and KYB
// into a single 0-100 score. Fully deterministic — no AI, no ML.
type RiskSignals struct {
	KYCScore  *int // nil if not run
	AMLScore  *int // nil if not run
	KYBScore  *int // nil if not run
}

type CompositeScore struct {
	Score      int    `json:"score"`
	Level      string `json:"level"` // low, medium, high, critical
	Signals    int    `json:"signals_evaluated"`
}

func ComputeCompositeRisk(signals RiskSignals) CompositeScore {
	total := 0
	count := 0

	// KYC carries 40% weight
	if signals.KYCScore != nil {
		total += (*signals.KYCScore * 40) / 100
		count++
	}

	// AML carries 40% weight — most important signal
	if signals.AMLScore != nil {
		total += (*signals.AMLScore * 40) / 100
		count++
	}

	// KYB carries 20% weight
	if signals.KYBScore != nil {
		total += (*signals.KYBScore * 20) / 100
		count++
	}

	if count == 0 {
		return CompositeScore{Score: 50, Level: "medium", Signals: 0}
	}

	// Normalize to 0-100
	score := total
	if count < 3 {
		// Boost score slightly if not all signals present (uncertainty penalty)
		score += (3 - count) * 5
	}
	if score > 100 {
		score = 100
	}

	level := riskLevel(score)

	return CompositeScore{
		Score:   score,
		Level:   level,
		Signals: count,
	}
}

func riskLevel(score int) string {
	switch {
	case score <= 20:
		return "low"
	case score <= 50:
		return "medium"
	case score <= 75:
		return "high"
	default:
		return "critical"
	}
}
