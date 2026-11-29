package ports

import "context"

type ClientMessageReader interface {
	FindByClientMessage(context.Context, Scope, string, string) (*Accepted, error)
}
