package validation

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"qpass/internal/shared/apperror"
)

// Validator wraps go-playground/validator/v10 with JSON field-name reporting.
type Validator struct {
	engine *validator.Validate
}

func New() *Validator {
	engine := validator.New(validator.WithRequiredStructEnabled())
	engine.RegisterTagNameFunc(func(field reflect.StructField) string {
		name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		if name == "" {
			return field.Name
		}
		return name
	})
	return &Validator{engine: engine}
}

// Validate validates value and returns a structured *apperror.Error on failure.
func (v *Validator) Validate(value any) error {
	err := v.engine.Struct(value)
	if err == nil {
		return nil
	}
	var valErrs validator.ValidationErrors
	if !errors.As(err, &valErrs) {
		return apperror.Validation("The request contains invalid fields.")
	}
	details := make([]apperror.FieldError, 0, len(valErrs))
	for _, fe := range valErrs {
		details = append(details, mapFieldError(fe))
	}
	return apperror.Validation("The request contains invalid fields.", details...)
}

func mapFieldError(fe validator.FieldError) apperror.FieldError {
	field := fe.Field()
	switch fe.Tag() {
	case "required":
		return apperror.FieldError{Field: field, Code: "REQUIRED", Message: fmt.Sprintf("%s is required.", field)}
	case "uuid":
		return apperror.FieldError{Field: field, Code: "INVALID_UUID", Message: fmt.Sprintf("%s must be a valid UUID.", field)}
	case "min":
		return apperror.FieldError{Field: field, Code: "TOO_SHORT", Message: fmt.Sprintf("%s must be at least %s.", field, fe.Param())}
	case "max":
		return apperror.FieldError{Field: field, Code: "TOO_LONG", Message: fmt.Sprintf("%s must be at most %s.", field, fe.Param())}
	case "gte":
		return apperror.FieldError{Field: field, Code: "TOO_SMALL", Message: fmt.Sprintf("%s must be at least %s.", field, fe.Param())}
	case "lte":
		return apperror.FieldError{Field: field, Code: "TOO_LARGE", Message: fmt.Sprintf("%s must be at most %s.", field, fe.Param())}
	case "oneof":
		return apperror.FieldError{Field: field, Code: "INVALID_OPTION", Message: fmt.Sprintf("%s must be one of [%s].", field, fe.Param())}
	default:
		return apperror.FieldError{Field: field, Code: "INVALID_VALUE", Message: fmt.Sprintf("%s failed %s validation.", field, fe.Tag())}
	}
}
