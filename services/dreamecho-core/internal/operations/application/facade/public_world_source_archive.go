package facade

import (
	"bytes"
	"context"
	content "dreamecho.local/core/internal/content/application/facade"
	"encoding/json"
)

func (p *PublicCore) sourceArchiveResponse(ref string, value any) (PublicResponse, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	e := encoder.Encode(value)
	raw := bytes.TrimSuffix(buffer.Bytes(), []byte{10})
	if e != nil || len(raw) > 10*1048576 {
		return PublicResponse{}, unavailable()
	}
	raw, e = canonical(raw)
	if e != nil || p.config.Validator.Validate("#/$defs/"+ref, raw) != nil {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: 200, Headers: map[string]string{"Cache-Control": "no-store"}, Body: raw}, nil
}
func (p *PublicCore) readWorldSourceArchive(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() || p.config.WorldSourceArchives == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 4096 || p.config.Validator.Validate("#/$defs/WorldSourceArchiveReadQueryV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var q content.WorldSourceArchiveQuery
	if json.Unmarshal(r.Body, &q) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	q.PackageID = r.Parameters["packageId"]
	return p.readContentProjection(ctx, r, func(tx context.Context) (PublicResponse, error) {
		out, e := p.config.WorldSourceArchives.Read(tx, contentOwner(r), q)
		if e != nil {
			return PublicResponse{}, e
		}
		var value any
		switch out.Availability {
		case "none":
			value = map[string]any{"availability": "none"}
		case "available":
			value = map[string]any{"availability": "available", "metadata": out.Metadata, "payloadJson": out.PayloadJSON}
		case "unavailable":
			value = map[string]any{"availability": "unavailable", "metadata": out.Metadata, "reason": out.Reason, "unavailableAt": stamp(out.UnavailableAt)}
		default:
			return PublicResponse{}, content.ErrInvalid
		}
		return p.sourceArchiveResponse("WorldSourceArchiveSnapshotV1", value)
	})
}
func (p *PublicCore) eraseWorldSourceArchive(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() || p.config.WorldSourceArchives == nil {
		return PublicResponse{}, unavailable()
	}
	if len(r.Body) > 4096 || p.config.Validator.Validate("#/$defs/WorldSourceArchiveErasureRequestV1", r.Body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	var body struct {
		PayloadSHA256 string `json:"payloadSha256"`
	}
	if json.Unmarshal(r.Body, &body) != nil {
		return PublicResponse{}, publicError(ErrInvalid)
	}
	id, e := newPublicID("erasure")
	if e != nil {
		return PublicResponse{}, unavailable()
	}
	var response PublicResponse
	k, e := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.contentAuthorize(tx, r); e != nil {
			return e
		}
		if e := p.contentAuthority(tx, r, true); e != nil {
			return e
		}
		out, e := p.config.WorldSourceArchives.Erase(tx, contentOwner(r), content.WorldSourceArchiveErasureCommand{ArchiveID: r.Parameters["archiveId"], PayloadSHA256: body.PayloadSHA256, ErasureID: id})
		if e != nil {
			return e
		}
		response, e = p.sourceArchiveResponse("WorldSourceArchiveErasureV1", out)
		if e != nil {
			return e
		}
		return p.contentAdmission(tx, r)
	})
	if k == Reconciling {
		return PublicResponse{}, PublicFailure{503, "DREAMECHO_OPERATION_UNKNOWN_OUTCOME", false}
	}
	if e != nil {
		return PublicResponse{}, contentPublicError(e)
	}
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	return response, nil
}
