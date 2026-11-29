package postgres
import("errors";"dreamecho.local/core/internal/commerce/domain";"github.com/jackc/pgx/v5/pgconn")
func retailStorageError(e error)error{var pg *pgconn.PgError;if errors.As(e,&pg){switch pg.Code{case"23505","23514":return errors.Join(domain.ErrRetailConflict,e);case"42501":return errors.Join(domain.ErrRetailUnavailable,e);case"22P02","22007":return errors.Join(domain.ErrRetailInvalid,e)}};return e}
