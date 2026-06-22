package services

import (
	"oryn/internal/models"
	"oryn/internal/providers"
)

// Evaluate takes a normalized provider result and returns a deterministic
// compliance decision. No ML, no AI — pure rules. Every path is auditable.
func Evaluate(result *providers.ProviderResult) (models.Decision, int) {
	// Smile ID result codes:
	// 0810 = Approved (ID matched)
	// 0820 = Rejected (ID not found)
	// 0822 = Rejected (ID invalid)
	// 0823 = Rejected (name mismatch)
	// 1010 = Processing (not yet complete)
	// 1012 = ID Number Validated (sync ID verification success)
	// 1013 = Unable to validate ID - Not Found

	switch result.ResultCode {
	case "0810", "1012":
		return models.DecisionApproved, computeRiskScore(result, 15)

	case "0820", "0822", "0823", "1013":
		return models.DecisionRejected, computeRiskScore(result, 85)

	default:
		// Unknown or partial result → manual review
		return models.DecisionManualReview, computeRiskScore(result, 50)
	}
}

// computeRiskScore produces a 0–100 score based on provider signals.
// Lower = safer. Base score is the starting point; signals adjust it.
func computeRiskScore(result *providers.ProviderResult, base int) int {
	score := base

	// Penalise if liveness check failed
	if v, ok := result.Actions["Liveness_Check"]; ok && v != "Passed" {
		score += 15
	}

	// Penalise if selfie match failed
	if v, ok := result.Actions["Selfie_To_ID_Face_Comparison"]; ok && v != "Passed" {
		score += 10
	}

	// Penalise if document authenticity failed
	if v, ok := result.Actions["Document_Check"]; ok && v != "Passed" {
		score += 10
	}

	// Clamp to 0–100
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	return score
}
