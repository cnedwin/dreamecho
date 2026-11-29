package postgres

import (
	"context"
	"errors"
)

var ErrObserverScope = errors.New("observer scope cannot be widened or switched")

// WithinObserver narrows an existing Core-owned transaction to one independently
// authorized character. It opens no transaction and grants no business access.
// Empty observer is public-only under RLS, never an all-character wildcard.
// A caller already bound to one character cannot switch to a different one.
func WithinObserver(ctx context.Context, observer string, fn func(context.Context) error) (result error) {
	if !typedID(observer, "character") || fn == nil {
		return ErrObserverScope
	}
	tx, err := Session(ctx)
	if err != nil {
		return err
	}
	var prior string
	if err = tx.QueryRow(ctx, "SELECT coalesce(current_setting('dreamecho.observer_id',true),'')").Scan(&prior); err != nil {
		return err
	}
	if prior != "" && prior != observer {
		return ErrObserverScope
	}
	if prior == observer {
		return fn(ctx)
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('dreamecho.observer_id',$1,true)", observer); err != nil {
		return err
	}
	defer func() {
		_, err := tx.Exec(ctx, "SELECT set_config('dreamecho.observer_id',$1,true)", prior)
		if err != nil {
			// A recoverable optional-read miss must not hide failure to restore
			// the transaction's public observer before a fallback continues.
			result = errors.Join(result, errors.New("observer restoration failed"), err)
		}
	}()
	return fn(ctx)
}
