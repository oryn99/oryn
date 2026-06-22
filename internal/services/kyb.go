package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type KYBService struct {
	db         *sql.DB
	audit      *audit.Logger
	apiKey     string
	partnerID  string
	httpClient *http.Client
}

func NewKYBService(db *sql.DB, audit *audit.Logger, apiKey, partnerID string) *KYBService {
	return &KYBService{
		db:         db,
		audit:      audit,
		apiKey:     apiKey,
		partnerID:  partnerID,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type KYBInput struct {
	OrganizationID     string
	BusinessName       string
	Country            string
	RegistrationNumber string
}

type KYBResult struct {
	ID                 string    `json:"id"`
	OrganizationID     string    `json:"organization_id"`
	BusinessName       string    `json:"business_name"`
	Country            string    `json:"country"`
	RegistrationNumber string    `json:"registration_number"`
	Status             string    `json:"status"`
	Decision           string    `json:"decision"`
	RiskScore          int       `json:"risk_score"`
	ProviderJobID      string    `json:"provider_job_id,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

func (s *KYBService) generateSignature(timestamp string) string {
	mac := hmac.New(sha256.New, []byte(s.apiKey))
	mac.Write([]byte(timestamp))
	mac.Write([]byte(s.partnerID))
	mac.Write([]byte("sid_request"))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (s *KYBService) RunCheck(ctx context.Context, input KYBInput) (*KYBResult, error) {
	id := uuid.NewString()
	jobID := uuid.NewString()
	now := time.Now().UTC()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO kyb_checks (id, organization_id, business_name, country, registration_number, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'pending', $6, $6)
	`, id, input.OrganizationID, input.BusinessName, input.Country, input.RegistrationNumber, now)
	if err != nil {
		return nil, fmt.Errorf("kyb: insert: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "kyb.check_created", id, map[string]interface{}{
		"business_name": input.BusinessName,
		"country":       input.Country,
	})

	timestamp := now.Format("2006-01-02T15:04:05.000Z")
	signature := s.generateSignature(timestamp)

	// Smile ID Business Verification (job_type 7)
	payload := map[string]interface{}{
		"partner_id":          s.partnerID,
		"signature":           signature,
		"timestamp":           timestamp,
		"country":             input.Country,
		"id_type":             "BUSINESS_REGISTRATION",
		"id_number":           input.RegistrationNumber,
		"business_name":       input.BusinessName,
		"partner_params": map[string]interface{}{
			"job_id":   jobID,
			"user_id":  jobID,
			"job_type": 7,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("kyb: marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://testapi.smileidentity.com/v1/business_verification", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("kyb: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("kyb: http: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("kyb: read response: %w", err)
	}

	var smileResp struct {
		SmileJobID string `json:"SmileJobID"`
		ResultCode string `json:"ResultCode"`
		ResultText string `json:"ResultText"`
	}
	json.Unmarshal(raw, &smileResp)

	decision, riskScore := evaluateKYB(smileResp.ResultCode)

	_, err = s.db.ExecContext(ctx, `
		UPDATE kyb_checks
		SET status='completed', decision=$1, risk_score=$2, provider_job_id=$3, provider_raw=$4, updated_at=$5
		WHERE id=$6
	`, decision, riskScore, smileResp.SmileJobID, string(raw), time.Now().UTC(), id)
	if err != nil {
		return nil, fmt.Errorf("kyb: update: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "kyb.decision_made", id, map[string]interface{}{
		"decision":   decision,
		"risk_score": riskScore,
	})

	return &KYBResult{
		ID:                 id,
		OrganizationID:     input.OrganizationID,
		BusinessName:       input.BusinessName,
		Country:            input.Country,
		RegistrationNumber: input.RegistrationNumber,
		Status:             "completed",
		Decision:           decision,
		RiskScore:          riskScore,
		ProviderJobID:      smileResp.SmileJobID,
		CreatedAt:          now,
	}, nil
}

func evaluateKYB(resultCode string) (string, int) {
	switch resultCode {
	case "1012", "1020":
		return "approved", 10
	case "1021", "1022":
		return "manual_review", 55
	default:
		return "manual_review", 50
	}
}
