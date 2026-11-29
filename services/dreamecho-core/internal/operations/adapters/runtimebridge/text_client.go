package runtimebridge

import (
	"context"
	"encoding/json"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/platform/wire"
)

const textResultProtocol = "text-observation-v1"
const textMaxSafe uint64 = 9007199254740991

// TextClient explicitly negotiates the new candidate-observation envelope. It
// shares the existing one-shot permit and no-retry transport; the default Client
// continues to require the legacy result shape with no negotiation header.
type TextClient struct{ client *Client }

func NewTextClient(config ClientConfig, v *wire.Validator) (*TextClient, error) {
	c, err := NewClient(config, v)
	if err != nil {
		return nil, err
	}
	return c.WithTextObservations()
}
func (c *Client) WithTextObservations() (*TextClient, error) {
	if !c.supportsTextResults() {
		return nil, ErrBoundary
	}
	return &TextClient{client: c}, nil
}
func (c *Client) supportsTextResults() bool {
	return c != nil && c.validator != nil && c.validator.Validate("#/$defs/RuntimeTextExecutionResultV1", []byte(`{"schemaVersion":"1","result":{"status":"rejected","proposals":[],"attemptedProviderCallIds":[],"fixtureOnly":false,"errorCode":"text_protocol_configuration_check"},"observations":[]}`)) == nil
}
func (c *TextClient) Close() {
	if c != nil && c.client != nil {
		c.client.Close()
	}
}
func (c *TextClient) Execute(ctx context.Context, permit *core.DispatchPermit) (Result, error) {
	if c == nil || c.client == nil {
		return Result{}, ErrBoundary
	}
	return c.client.execute(ctx, permit, true)
}

func (c *Client) decodeTextResult(raw []byte, spec core.DispatchSpec, provider string) ([]byte, []core.RuntimeTextObservation, error) {
	if c == nil || c.validator == nil || len(raw) > maximumBody || c.validator.Validate("#/$defs/RuntimeTextExecutionResultV1", raw) != nil {
		return nil, nil, ErrUnknown
	}
	var wrapper struct {
		Result       json.RawMessage `json:"result"`
		Observations []struct {
			ProviderIdentity        string          `json:"providerIdentity"`
			ProviderCallID          string          `json:"providerCallId"`
			DispatchAuthorizationID string          `json:"dispatchAuthorizationId"`
			RuntimeRequestHash      string          `json:"runtimeRequestHash"`
			ExecutionFence          uint64          `json:"executionFence"`
			AuthorityGeneration     uint64          `json:"authorityGeneration"`
			Transport               json.RawMessage `json:"transport"`
		} `json:"observations"`
	}
	if json.Unmarshal(raw, &wrapper) != nil {
		return nil, nil, ErrUnknown
	}
	var result struct {
		Status                   string
		AttemptedProviderCallIDs []string `json:"attemptedProviderCallIds"`
	}
	if json.Unmarshal(wrapper.Result, &result) != nil || len(result.AttemptedProviderCallIDs) > 1 || len(wrapper.Observations) != len(result.AttemptedProviderCallIDs) {
		return nil, nil, ErrUnknown
	}
	observations := make([]core.RuntimeTextObservation, 0, len(wrapper.Observations))
	for index, o := range wrapper.Observations {
		if result.AttemptedProviderCallIDs[index] != spec.ProviderCallID || o.ProviderCallID != spec.ProviderCallID || o.ProviderIdentity != provider || o.DispatchAuthorizationID != spec.DispatchID || o.RuntimeRequestHash != spec.RequestHash || o.ExecutionFence != spec.Fence || o.AuthorityGeneration != spec.AuthorityGeneration {
			return nil, nil, ErrUnknown
		}
		transport, err := decodeTextTransport(o.Transport)
		if err != nil {
			return nil, nil, err
		}
		switch result.Status {
		case "proposed":
			if transport.Response == nil || transport.Response.OutputState != "complete" || transport.Response.HTTPStatus != 200 {
				return nil, nil, ErrUnknown
			}
		case "provider_failed":
			if transport.NotSent == nil && (transport.Response == nil || transport.Response.OutputState != "none") {
				return nil, nil, ErrUnknown
			}
		case "provider_unknown":
			if transport.Unknown == nil && (transport.Response == nil || transport.Response.OutputState != "none") {
				return nil, nil, ErrUnknown
			}
		default:
			return nil, nil, ErrUnknown
		}
		observations = append(observations, core.RuntimeTextObservation{ProviderIdentity: o.ProviderIdentity, ProviderCallID: o.ProviderCallID, DispatchAuthorizationID: o.DispatchAuthorizationID, RuntimeRequestHash: o.RuntimeRequestHash, ExecutionFence: o.ExecutionFence, AuthorityGeneration: o.AuthorityGeneration, Transport: transport})
	}
	if len(observations) == 0 && result.Status != "rejected" {
		return nil, nil, ErrUnknown
	}
	return wrapper.Result, observations, nil
}

func decodeTextTransport(raw []byte) (core.RuntimeTextTransportObservation, error) {
	var tag struct{ State string }
	if json.Unmarshal(raw, &tag) != nil {
		return core.RuntimeTextTransportObservation{}, ErrUnknown
	}
	out := core.RuntimeTextTransportObservation{}
	switch tag.State {
	case "not_sent":
		var value core.RuntimeTextNotSentObservation
		if json.Unmarshal(raw, &value) != nil {
			return out, ErrUnknown
		}
		out.NotSent = &value
	case "unknown":
		var value core.RuntimeTextUnknownObservation
		if json.Unmarshal(raw, &value) != nil || (value.ObservedResponseBytes == 0) != (value.ObservedResponseBytesHash == nil) {
			return out, ErrUnknown
		}
		out.Unknown = &value
	case "response_received":
		var value struct {
			OutputState, ProviderRequestHash, ProviderResponseHash string
			HTTPStatus                                             uint16
			BillingItemID                                          *string
			Usage                                                  json.RawMessage
		}
		if json.Unmarshal(raw, &value) != nil {
			return out, ErrUnknown
		}
		var usage struct {
			Kind                                   string
			InputTokens, OutputTokens, TotalTokens uint64
			CachedInputTokens                      *uint64
		}
		if json.Unmarshal(value.Usage, &usage) != nil {
			return out, ErrUnknown
		}
		typedUsage := core.RuntimeTextUsageObservation{}
		switch usage.Kind {
		case "absent":
			typedUsage.Absent = true
		case "reported":
			if usage.InputTokens > textMaxSafe || usage.OutputTokens > textMaxSafe || usage.InputTokens > textMaxSafe-usage.OutputTokens || usage.TotalTokens != usage.InputTokens+usage.OutputTokens || usage.CachedInputTokens != nil && *usage.CachedInputTokens > usage.InputTokens {
				return out, ErrUnknown
			}
			typedUsage.Reported = &core.RuntimeTextReportedUsage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, TotalTokens: usage.TotalTokens, CachedInputTokens: usage.CachedInputTokens}
		default:
			return out, ErrUnknown
		}
		out.Response = &core.RuntimeTextResponseObservation{OutputState: value.OutputState, ProviderRequestHash: value.ProviderRequestHash, ProviderResponseHash: value.ProviderResponseHash, HTTPStatus: value.HTTPStatus, BillingItemID: value.BillingItemID, Usage: typedUsage}
	default:
		return out, ErrUnknown
	}
	return out, nil
}
