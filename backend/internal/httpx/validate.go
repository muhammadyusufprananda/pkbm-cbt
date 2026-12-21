package httpx

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-playground/validator/v10"
)

var validate = validator.New(validator.WithRequiredStructEnabled())

func DecodeAndValidate(r *http.Request, dst any) (map[string]string, error) {
	if err := DecodeJSON(r, dst); err != nil {
		return nil, err
	}
	if err := validate.Struct(dst); err != nil {
		var ve validator.ValidationErrors
		if errors.As(err, &ve) {
			fields := make(map[string]string, len(ve))
			for _, fe := range ve {
				fields[strings.ToLower(fe.Field())] = fe.Tag()
			}
			return fields, err
		}
		return nil, err
	}
	return nil, nil
}

func WriteValidationError(w http.ResponseWriter, fields map[string]string, err error) {
	if fields != nil {
		WriteError(w, http.StatusUnprocessableEntity, "VALIDATION_ERROR", "Data input tidak valid", fields)
		return
	}
	WriteError(w, http.StatusBadRequest, "BAD_REQUEST", "Format JSON tidak valid: "+err.Error())
}
