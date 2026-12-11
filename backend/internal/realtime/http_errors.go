package realtime

import "github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"

func appError(code string, message string) error {
	return apperror.New(code, message, false, nil)
}
