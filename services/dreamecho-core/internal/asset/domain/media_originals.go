package domain

import "time"

type ShareSnapshot struct {
	GrantID      string    `json:"grantId"`
	AssetID      string    `json:"assetId"`
	AssetVersion uint64    `json:"assetVersion"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// ApprovalHash identifies the normalized original approval, with revoked=false.
// Current revocation is returned separately and never reactivates that approval.
type LicenseSnapshot struct {
	LicenseID    string    `json:"licenseId"`
	Version      string    `json:"licenseVersion"`
	EvidenceHash string    `json:"evidenceHash"`
	ApprovalHash string    `json:"approvalHash"`
	ValidUntil   time.Time `json:"validUntil"`
	Revoked      bool      `json:"revoked"`
}

type ErasureSnapshot struct {
	AssetID       string `json:"assetId"`
	PhysicalState string `json:"physicalState"`
	Versions      uint64 `json:"versions"`
	Pending       uint64 `json:"pending"`
	Erased        uint64 `json:"erased"`
}
