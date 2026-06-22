package models

import "time"

type Organization struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type APIKey struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	KeyPrefix      string    `json:"key_prefix"`
	CreatedAt      time.Time `json:"created_at"`
}

type VerificationStatus string

const (
	StatusPending        VerificationStatus = "pending"
	StatusProviderCalled VerificationStatus = "provider_called"
	StatusCompleted      VerificationStatus = "completed"
	StatusFailed         VerificationStatus = "failed"
)

type Decision string

const (
	DecisionApproved     Decision = "approved"
	DecisionManualReview Decision = "manual_review"
	DecisionRejected     Decision = "rejected"
)

type Verification struct {
	ID             string             `json:"id"`
	OrganizationID string             `json:"organization_id"`
	Type           string             `json:"type"`
	Country        string             `json:"country"`
	WalletAddress  string             `json:"wallet_address,omitempty"`
	Status         VerificationStatus `json:"status"`
	ProviderJobID  string             `json:"provider_job_id,omitempty"`
	Decision       *Decision          `json:"decision,omitempty"`
	RiskScore      *int               `json:"risk_score,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

type VerificationResult struct {
	ID             string    `json:"id"`
	VerificationID string    `json:"verification_id"`
	ProviderRaw    string    `json:"provider_raw"`
	Decision       Decision  `json:"decision"`
	RiskScore      int       `json:"risk_score"`
	CreatedAt      time.Time `json:"created_at"`
}

type AuditEvent struct {
	ID             string      `json:"id"`
	OrganizationID string      `json:"organization_id"`
	EventType      string      `json:"event_type"`
	ResourceID     string      `json:"resource_id"`
	Payload        interface{} `json:"payload"`
	CreatedAt      time.Time   `json:"created_at"`
}
