package domain

// Discovery returns identities only. The worker must enter the actual World
// transaction and recheck independent authority before touching local bytes.
type ProviderBuiltinVoiceErasure struct {
	Scope       Scope
	OperationID string
}
