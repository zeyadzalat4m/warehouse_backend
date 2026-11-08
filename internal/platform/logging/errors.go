package logging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.mongodb.org/mongo-driver/mongo"
)

func BackendError(ctx context.Context, operation string, err error) {
	var commandError mongo.CommandError
	if errors.As(err, &commandError) {
		slog.ErrorContext(ctx, operation, "mongo_code", commandError.Code, "mongo_code_name", commandError.Name)
		return
	}
	slog.ErrorContext(ctx, operation, "error_type", fmt.Sprintf("%T", err))
}
