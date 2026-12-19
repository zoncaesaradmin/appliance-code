package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"appliance-code/services/provider-svc/internal/provider"
)

func (v *HTTPProviderZonityCatalog) EnrollServiceProvider(ctx context.Context, user string) error {
	payload, err := json.Marshal(map[string]string{"application_user_id": user})
	if err != nil {
		return err
	}
	var result struct {
		WorkType string `json:"work_type"`
	}
	status, err := v.requestIdentity(ctx, http.MethodPost, "/internal/v1/work/enroll-service-provider", payload, &result)
	switch {
	case status == http.StatusConflict:
		return provider.ErrWorkTypeConflict
	case status == http.StatusBadRequest:
		return provider.ErrInvalid
	case status == http.StatusForbidden:
		return provider.ErrForbidden
	case err != nil:
		return err
	case result.WorkType != "service-provider":
		return provider.ErrUnavailable
	default:
		return nil
	}
}
