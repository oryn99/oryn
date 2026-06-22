package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"oryn/internal/audit"
)

type StellarMonitor struct {
	db         *sql.DB
	audit      *audit.Logger
	httpClient *http.Client
}

func NewStellarMonitor(db *sql.DB, audit *audit.Logger) *StellarMonitor {
	return &StellarMonitor{
		db:         db,
		audit:      audit,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

type MonitorInput struct {
	OrganizationID string
	WalletAddress  string
	Network        string
}

type FlaggedTransaction struct {
	ID            string    `json:"id"`
	WalletAddress string    `json:"wallet_address"`
	TxHash        string    `json:"tx_hash"`
	Amount        string    `json:"amount"`
	Asset         string    `json:"asset"`
	FlagReason    string    `json:"flag_reason"`
	RiskScore     int       `json:"risk_score"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

func (s *StellarMonitor) AddMonitor(ctx context.Context, input MonitorInput) error {
	id := uuid.NewString()
	network := input.Network
	if network == "" {
		network = "stellar"
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO transaction_monitors (id, organization_id, wallet_address, network, enabled, created_at)
		VALUES ($1, $2, $3, $4, true, $5)
		ON CONFLICT DO NOTHING
	`, id, input.OrganizationID, input.WalletAddress, network, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("monitor: insert: %w", err)
	}

	s.audit.Log(ctx, input.OrganizationID, "monitor.added", id, map[string]interface{}{
		"wallet_address": input.WalletAddress,
		"network":        network,
	})

	return nil
}

// ScanWallet fetches recent Stellar transactions and flags suspicious ones
func (s *StellarMonitor) ScanWallet(ctx context.Context, orgID, walletAddress string) ([]FlaggedTransaction, error) {
	// Call Stellar Horizon API (testnet)
	url := fmt.Sprintf("https://horizon-testnet.stellar.org/accounts/%s/payments?limit=10&order=desc", walletAddress)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("stellar: build request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("stellar: http: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("stellar: read: %w", err)
	}

	var horizonResp struct {
		Embedded struct {
			Records []struct {
				ID          string `json:"id"`
				Type        string `json:"type"`
				Amount      string `json:"amount"`
				AssetType   string `json:"asset_type"`
				AssetCode   string `json:"asset_code"`
				From        string `json:"from"`
				To          string `json:"to"`
			} `json:"records"`
		} `json:"_embedded"`
	}
	json.Unmarshal(raw, &horizonResp)

	var flagged []FlaggedTransaction

	for _, tx := range horizonResp.Embedded.Records {
		reason, riskScore := s.evaluateTransaction(tx.Amount, tx.AssetCode, tx.AssetType)
		if reason == "" {
			continue
		}

		asset := tx.AssetCode
		if asset == "" {
			asset = tx.AssetType
		}

		flag := FlaggedTransaction{
			ID:            uuid.NewString(),
			WalletAddress: walletAddress,
			TxHash:        tx.ID,
			Amount:        tx.Amount,
			Asset:         asset,
			FlagReason:    reason,
			RiskScore:     riskScore,
			Status:        "flagged",
			CreatedAt:     time.Now().UTC(),
		}

		s.db.ExecContext(ctx, `
			INSERT INTO flagged_transactions
			(id, organization_id, wallet_address, tx_hash, amount, asset, flag_reason, risk_score, status, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT DO NOTHING
		`, flag.ID, orgID, walletAddress, tx.ID, tx.Amount, asset, reason, riskScore, "flagged", flag.CreatedAt)

		s.audit.Log(ctx, orgID, "transaction.flagged", flag.ID, map[string]interface{}{
			"wallet":     walletAddress,
			"tx_hash":    tx.ID,
			"flag":       reason,
			"risk_score": riskScore,
		})

		flagged = append(flagged, flag)
	}

	if flagged == nil {
		flagged = []FlaggedTransaction{}
	}

	return flagged, nil
}

// evaluateTransaction applies simple rules to flag suspicious transactions
func (s *StellarMonitor) evaluateTransaction(amount, assetCode, assetType string) (string, int) {
	// Flag large native XLM transfers (over 10000 XLM)
	if assetType == "native" && amount > "10000" {
		return "large_xlm_transfer", 70
	}

	// Flag unknown assets
	if assetType == "credit_alphanum4" && assetCode == "" {
		return "unknown_asset", 60
	}

	return "", 0
}

func (s *StellarMonitor) GetFlagged(ctx context.Context, orgID, walletAddress string) ([]FlaggedTransaction, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, wallet_address, tx_hash, amount, asset, flag_reason, risk_score, status, created_at
		FROM flagged_transactions
		WHERE organization_id=$1 AND wallet_address=$2
		ORDER BY created_at DESC
	`, orgID, walletAddress)
	if err != nil {
		return nil, fmt.Errorf("stellar: get flagged: %w", err)
	}
	defer rows.Close()

	var results []FlaggedTransaction
	for rows.Next() {
		var f FlaggedTransaction
		var txHash sql.NullString
		rows.Scan(&f.ID, &f.WalletAddress, &txHash, &f.Amount, &f.Asset, &f.FlagReason, &f.RiskScore, &f.Status, &f.CreatedAt)
		f.TxHash = txHash.String
		results = append(results, f)
	}
	if results == nil {
		results = []FlaggedTransaction{}
	}
	return results, nil
}
