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

type AMLService struct {
	db         *sql.DB
	audit      *audit.Logger
	apiKey     string
	partnerID  string
	httpClient *http.Client
}

func NewAMLService(db *sql.DB, audit *audit.Logger, apiKey, partnerID string) *AMLService {
	return &AMLService{
		db:         db,
		audit:      audit,
		apiKey:     apiKey,
		partnerID:  partnerID,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type AMLCheckInput struct {
	OrganizationID string
	FullName       string
	Country        string
	DOB            string // optional, yyyy-mm-dd
}

type AMLFlag struct {
	Type   string `json:"type"`   // "sanctions", "pep", "adverse_media"
	Detail string `json:"detail"`
}

type AMLCheckResult struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	FullName       string    `json:"full_name"`
	Country        string    `json:"country"`
	Status         string    `json:"status"`
	Decision       string    `json:"decision"`
	RiskScore      int       `json:"risk_score"`
	Flags          []AMLFlag `json:"flags"`
	CreatedAt      time.Time `json:"created_at"`
}

func (s *AMLService) generateSignature(timestamp string) string {
	mac := hmac.New(sha256.New, []byte(s.apiKey))
	mac.Write([]byte(timestamp))
	mac.Write([]byte(s.partnerID))
	mac.Write([]byte("sid_request"))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (s *AMLService) RunCheck(ctx context.Context, input AMLCheckInput) (*AMLCheckResult, error) {
	id := uuid.NewString()
	jobID := uuid.NewString()
	now := time.Now().UTC()

	// Persist initial record
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO aml_checks (id, organization_id, full_name, country, dob, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'pending', $6, $6)
	`, id, input.OrganizationID, input.FullName, input.Country, input.DOB, now)
	if err != nil {
		return nil, fmt.Errorf("aml: insert: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "aml.check_created", id, map[string]interface{}{
		"full_name": input.FullName,
		"country":   input.Country,
	})

	// Build Smile ID AML payload (job_type 10)
	timestamp := now.Format("2006-01-02T15:04:05.000Z")
	signature := s.generateSignature(timestamp)

	payload := map[string]interface{}{
		"partner_id": s.partnerID,
		"signature":  signature,
		"timestamp":  timestamp,
		"full_name":  input.FullName,
		"countries":  []string{input.Country},
		"user_id":    jobID,
		"partner_params": map[string]interface{}{
			"job_id":   jobID,
			"user_id":  jobID,
			"job_type": 10,
		},
	}

	if input.DOB != "" {
		payload["dob"] = input.DOB
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("aml: marshal: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://testapi.smileidentity.com/v1/aml", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("aml: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("aml: http: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("aml: read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		s.audit.Log(ctx, input.OrganizationID, "aml.provider_error", id, map[string]interface{}{
			"error": string(raw),
		})
		return nil, fmt.Errorf("aml: provider error %d: %s", resp.StatusCode, string(raw))
	}

	// Parse Smile ID AML response
	var smileResp struct {
		SmileJobID      string `json:"SmileJobID"`
		NoOfPersonsFound int   `json:"no_of_persons_found"`
		People          []struct {
			Name         string   `json:"name"`
			Sanctions    []interface{} `json:"sanctions"`
			PEP          interface{}   `json:"pep"`
			AdverseMedia []interface{} `json:"adverse_media"`
		} `json:"people"`
	}
	json.Unmarshal(raw, &smileResp)

	// Build flags and decision
	var flags []AMLFlag
	for _, person := range smileResp.People {
		if len(person.Sanctions) > 0 {
			flags = append(flags, AMLFlag{Type: "sanctions", Detail: person.Name})
		}
		if person.PEP != nil {
			flags = append(flags, AMLFlag{Type: "pep", Detail: person.Name})
		}
		if len(person.AdverseMedia) > 0 {
			flags = append(flags, AMLFlag{Type: "adverse_media", Detail: person.Name})
		}
	}

	decision, riskScore := evaluateAML(smileResp.NoOfPersonsFound, flags)

	// Persist flags as JSON
	flagsJSON, _ := json.Marshal(flags)

	_, err = s.db.ExecContext(ctx, `
		UPDATE aml_checks
		SET status='completed', decision=$1, risk_score=$2, flags=$3, provider_job_id=$4, provider_raw=$5, updated_at=$6
		WHERE id=$7
	`, decision, riskScore, flagsJSON, smileResp.SmileJobID, string(raw), time.Now().UTC(), id)
	if err != nil {
		return nil, fmt.Errorf("aml: update: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "aml.decision_made", id, map[string]interface{}{
		"decision":   decision,
		"risk_score": riskScore,
		"flags":      flags,
	})

	return &AMLCheckResult{
		ID:             id,
		OrganizationID: input.OrganizationID,
		FullName:       input.FullName,
		Country:        input.Country,
		Status:         "completed",
		Decision:       decision,
		RiskScore:      riskScore,
		Flags:          flags,
		CreatedAt:      now,
	}, nil
}

// evaluateAML is deterministic — no AI, pure rules
func evaluateAML(personsFound int, flags []AMLFlag) (string, int) {
	if personsFound == 0 || len(flags) == 0 {
		return "pass", 5
	}

	hasSanctions := false
	hasPEP := false

	for _, f := range flags {
		if f.Type == "sanctions" {
			hasSanctions = true
		}
		if f.Type == "pep" {
			hasPEP = true
		}
	}

	if hasSanctions {
		return "fail", 95
	}
	if hasPEP {
		return "review", 65
	}

	return "review", 50
}
