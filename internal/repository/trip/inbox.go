package trip

import (
	"context"
	"errors"
	"fmt"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *Repository) SaveCommand(ctx context.Context, commandID uuid.UUID, tripID string) (bool, error) {
	q := r.getQuerier(ctx)

	sql, args, err := squirrel.Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		PlaceholderFormat(squirrel.Dollar).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build insert command: %w", err)
	}

	_, err = q.Exec(ctx, sql, args...)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return false, nil
		}
		return false, fmt.Errorf("insert command: %w", err)
	}
	return true, nil
}
