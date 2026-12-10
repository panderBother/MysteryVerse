package realtime

import "github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"

func dependencyError(message string) error {
	return apperror.New("DEPENDENCY_ERROR", message, true, nil)
}
