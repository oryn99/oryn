package handlers

import (
	"encoding/json"
	"net/http"

	"oryn/internal/services"
)

func RiskScore(w http.ResponseWriter, r *http.Request) {
	var input struct {
		KYCScore *int `json:"kyc_score"`
		AMLScore *int `json:"aml_score"`
		KYBScore *int `json:"kyb_score"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	result := services.ComputeCompositeRisk(services.RiskSignals{
		KYCScore: input.KYCScore,
		AMLScore: input.AMLScore,
		KYBScore: input.KYBScore,
	})

	writeJSON(w, http.StatusOK, result)
}
