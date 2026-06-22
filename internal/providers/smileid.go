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

func (s *SmileIDProvider) StartVerification(ctx context.Context, req VerificationRequest) (string, error) {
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
		return "", fmt.Errorf("smileid: marshal payload: %w", err)
	}

	log.Printf("smileid: timestamp=%q signature=%q", timestamp, signature[:16])
	log.Printf("smileid: payload=%s", string(body))

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, smileIDBaseURL+"/id_verification", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("smileid: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("smileid: http request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("smileid: read response: %w", err)
	}

	log.Printf("smileid: response status=%d body=%s", resp.StatusCode, string(respBody))

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("smileid: unexpected status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		SmileJobID string `json:"SmileJobID"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("smileid: parse response: %w", err)
	}

	return result.SmileJobID, nil
}

func (s *SmileIDProvider) GetResult(ctx context.Context, providerJobID string) (*ProviderResult, error) {
	return &ProviderResult{}, nil
}

func (s *SmileIDProvider) ValidateWebhookSignature(payload []byte, signature string) error {
	mac := hmac.New(sha256.New, []byte(s.WebhookSecret))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return fmt.Errorf("smileid: invalid webhook signature")
	}
	return nil
}

func (s *SmileIDProvider) ParseWebhookEvent(payload []byte) (*ProviderResult, error) {
	var event struct {
		SmileJobID string            `json:"SmileJobID"`
		ResultCode string            `json:"result_code"`
		ResultText string            `json:"result_text"`
		Actions    map[string]string `json:"actions"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("smileid: parse webhook: %w", err)
	}
	return &ProviderResult{
		ProviderJobID: event.SmileJobID,
		ResultCode:    event.ResultCode,
		ResultText:    event.ResultText,
		Actions:       event.Actions,
		Raw:           string(payload),
	}, nil
}