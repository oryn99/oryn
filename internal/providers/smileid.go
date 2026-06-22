package providers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

const smileIDBaseURL = "https://testapi.smileidentity.com/v1"

type SmileIDProvider struct {
	APIKey        string
	APISecret     string
	WebhookSecret string
	PartnerID     string
	httpClient    *http.Client
}

func NewSmileID(apiKey, apiSecret, webhookSecret, partnerID string) *SmileIDProvider {
	return &SmileIDProvider{
		APIKey:        apiKey,
		APISecret:     apiSecret,
		WebhookSecret: webhookSecret,
		PartnerID:     partnerID,
		httpClient:    &http.Client{Timeout: 30 * time.Second},
	}
}

// generateSignature follows Smile ID spec exactly:
// HMAC-SHA256(api_key, timestamp + partner_id + "sid_request") → Base64
func (s *SmileIDProvider) generateSignature(timestamp string) string {
	mac := hmac.New(sha256.New, []byte(s.APIKey))
	mac.Write([]byte(timestamp))
	mac.Write([]byte(s.PartnerID))
	mac.Write([]byte("sid_request"))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (s *SmileIDProvider) StartVerification(ctx context.Context, req VerificationRequest) (*StartVerificationResult, error) {
	// Smile ID requires millisecond precision timestamp
	timestamp := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	signature := s.generateSignature(timestamp)

	payload := map[string]interface{}{
		"partner_id": s.PartnerID,
		"signature":  signature,
		"timestamp":  timestamp,
		"country":    req.Country,
		"id_type":    req.IDType,
		"id_number":  req.IDNumber,
		"first_name": req.FirstName,
		"last_name":  req.LastName,
		"job_type":   5,
		"partner_params": map[string]interface{}{
			"job_id":   req.JobID,
			"user_id":  req.JobID,
			"job_type": 5,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("smileid: marshal payload: %w", err)
	}

	log.Printf("smileid: timestamp=%q signature=%q", timestamp, signature[:16])
	log.Printf("smileid: payload=%s", string(body))

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, smileIDBaseURL+"/id_verification", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("smileid: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("smileid: http request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("smileid: read response: %w", err)
	}

	log.Printf("smileid: response status=%d body=%s", resp.StatusCode, string(respBody))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("smileid: unexpected status %d: %s", resp.StatusCode, string(respBody))
	}

	parsed, err := parseSmileIDResult(respBody)
	if err != nil {
		return nil, fmt.Errorf("smileid: parse response: %w", err)
	}

	startResult := &StartVerificationResult{ProviderJobID: parsed.ProviderJobID}
	if isSmileIDFinalResult(respBody) {
		log.Printf("smileid: sync final result job_id=%s result_code=%s", parsed.ProviderJobID, parsed.ResultCode)
		startResult.SyncResult = parsed
	}

	return startResult, nil
}

func (s *SmileIDProvider) GetResult(ctx context.Context, providerJobID string) (*ProviderResult, error) {
	return &ProviderResult{}, nil
}

func (s *SmileIDProvider) ValidateWebhookSignature(payload []byte, signature string) error {
	// Sandbox: skip validation when webhook secret is not configured.
	if s.WebhookSecret == "" {
		return nil
	}
	if signature == "" {
		return fmt.Errorf("smileid: missing webhook signature")
	}

	mac := hmac.New(sha256.New, []byte(s.WebhookSecret))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return fmt.Errorf("smileid: invalid webhook signature")
	}
	return nil
}

func (s *SmileIDProvider) ParseWebhookEvent(payload []byte) (*ProviderResult, error) {
	result, err := parseSmileIDResult(payload)
	if err != nil {
		return nil, fmt.Errorf("smileid: parse webhook: %w", err)
	}
	return result, nil
}

func isSmileIDFinalResult(payload []byte) bool {
	var event struct {
		IsFinalResult string `json:"IsFinalResult"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return false
	}
	return event.IsFinalResult == "true"
}

func parseSmileIDResult(payload []byte) (*ProviderResult, error) {
	var event struct {
		SmileJobID string            `json:"SmileJobID"`
		ResultCode string            `json:"ResultCode"`
		ResultText string            `json:"ResultText"`
		Actions    map[string]string `json:"Actions"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, err
	}
	if event.SmileJobID == "" {
		return nil, fmt.Errorf("missing SmileJobID")
	}
	return &ProviderResult{
		ProviderJobID: event.SmileJobID,
		ResultCode:    event.ResultCode,
		ResultText:    event.ResultText,
		Actions:       event.Actions,
		Raw:           stripSmileIDPhoto(string(payload)),
	}, nil
}

// stripSmileIDPhoto removes the base64 photo from stored raw payloads.
func stripSmileIDPhoto(raw string) string {
	var data map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return raw
	}
	delete(data, "Photo")
	stripped, err := json.Marshal(data)
	if err != nil {
		return raw
	}
	return string(stripped)
}
