package providers

import "context"

// VerificationRequest is the normalized input Oryn sends to any provider.
type VerificationRequest struct {
	JobID     string
	Type      string // "kyc"
	Country   string
	FirstName string
	LastName  string
	IDNumber  string
	IDType    string // e.g. "PASSPORT", "DRIVERS_LICENSE"
}

// ProviderResult is the normalized output Oryn receives from any provider.
type ProviderResult struct {
	ProviderJobID string
	ResultCode    string // "0810" = approved, "0820" = rejected, etc.
	ResultText    string
	Actions       map[string]string
	Raw           string // raw JSON from provider, stored for audit
}

// StartVerificationResult is returned when a provider accepts a verification job.
// SyncResult is populated when the provider returns a final result in the same response.
type StartVerificationResult struct {
	ProviderJobID string
	SyncResult    *ProviderResult
}

// IdentityProvider is the interface every provider adapter must implement.
// Oryn business logic only depends on this interface — never on Smile ID directly.
type IdentityProvider interface {
	StartVerification(ctx context.Context, req VerificationRequest) (*StartVerificationResult, error)
	GetResult(ctx context.Context, providerJobID string) (*ProviderResult, error)
	ValidateWebhookSignature(payload []byte, signature string) error
	ParseWebhookEvent(payload []byte) (*ProviderResult, error)
}
