package errors_test

import (
	"net/http"
	"testing"
	"time"

	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/api/exceptions"
	validation "github.com/gosaz-dev/gosaz/validate"
)

// covers: F-errors-001
func TestAuthenticationFailedException(t *testing.T) {
	err := exceptions.NewAuthenticationFailed("")
	if err.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusUnauthorized)
	}
	if err.Code != "authentication_failed" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Authentication failed" {
		t.Fatalf("default message = %q", err.Message)
	}
	custom := exceptions.NewAuthenticationFailed("bad creds")
	if custom.Message != "bad creds" {
		t.Fatalf("custom message = %q", custom.Message)
	}
}

// covers: F-errors-002
func TestNotAuthenticatedException(t *testing.T) {
	err := exceptions.NewNotAuthenticated("")
	if err.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusUnauthorized)
	}
	if err.Code != "not_authenticated" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Authentication credentials were not provided" {
		t.Fatalf("default message = %q", err.Message)
	}
}

// covers: F-errors-003
func TestPermissionDeniedException(t *testing.T) {
	err := exceptions.NewPermissionDenied("")
	if err.Status != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusForbidden)
	}
	if err.Code != "permission_denied" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "You do not have permission to perform this action" {
		t.Fatalf("default message = %q", err.Message)
	}
}

// covers: F-errors-004
func TestThrottledException(t *testing.T) {
	err := exceptions.NewThrottled("", 30*time.Second)
	if err.Status != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusTooManyRequests)
	}
	if err.Code != "throttled" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Request was throttled" {
		t.Fatalf("default message = %q", err.Message)
	}
	if err.RetryAfter != 30*time.Second {
		t.Fatalf("retry_after = %v", err.RetryAfter)
	}
}

// covers: F-errors-005
func TestNotFoundException(t *testing.T) {
	err := exceptions.NewNotFound("")
	if err.Status != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusNotFound)
	}
	if err.Code != "not_found" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Not found" {
		t.Fatalf("default message = %q", err.Message)
	}
}

// covers: F-errors-006
func TestMethodNotAllowedException(t *testing.T) {
	err := exceptions.NewMethodNotAllowed([]string{"GET", "POST"})
	if err.Status != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusMethodNotAllowed)
	}
	if err.Code != "method_not_allowed" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Method not allowed" {
		t.Fatalf("message = %q", err.Message)
	}
	if len(err.AllowedMethods) != 2 || err.AllowedMethods[0] != "GET" || err.AllowedMethods[1] != "POST" {
		t.Fatalf("allowed methods = %v", err.AllowedMethods)
	}
}

// covers: F-errors-007
func TestParseErrorException(t *testing.T) {
	err := exceptions.NewParseError("")
	if err.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusBadRequest)
	}
	if err.Code != "parse_error" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Malformed request" {
		t.Fatalf("default message = %q", err.Message)
	}
}

// covers: F-errors-008
func TestUnsupportedMediaTypeException(t *testing.T) {
	err := exceptions.NewUnsupportedMediaType("")
	if err.Status != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusUnsupportedMediaType)
	}
	if err.Code != "unsupported_media_type" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Unsupported media type in request" {
		t.Fatalf("default message = %q", err.Message)
	}
}

// covers: F-errors-009
func TestValidationException(t *testing.T) {
	err := exceptions.NewValidationError(map[string][]string{
		"email": {"Invalid email format"},
		"name":  {"Name is required"},
	})
	if err.Status != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusBadRequest)
	}
	if err.Code != "validation_error" {
		t.Fatalf("code = %q", err.Code)
	}
	if len(err.Errors["email"]) != 1 || err.Errors["email"][0] != "Invalid email format" {
		t.Fatalf("email errors = %v", err.Errors["email"])
	}
	if len(err.Errors["name"]) != 1 || err.Errors["name"][0] != "Name is required" {
		t.Fatalf("name errors = %v", err.Errors["name"])
	}
	err.AddError("name", "Too short")
	if len(err.Errors["name"]) != 2 || err.Errors["name"][1] != "Too short" {
		t.Fatalf("after AddError name errors = %v", err.Errors["name"])
	}
	if !err.HasErrors() {
		t.Fatalf("HasErrors = false, want true")
	}
}

// covers: F-errors-018
func TestNotAcceptableException(t *testing.T) {
	err := exceptions.NewNotAcceptable("")
	if err.Status != http.StatusNotAcceptable {
		t.Fatalf("status = %d, want %d", err.Status, http.StatusNotAcceptable)
	}
	if err.Code != "not_acceptable" {
		t.Fatalf("code = %q", err.Code)
	}
	if err.Message != "Could not satisfy the request Accept header" {
		t.Fatalf("default message = %q", err.Message)
	}
}

// covers: F-errors-014
func TestSetTypeBaseURL(t *testing.T) {
	orig := apierrors.GetTypeBaseURL()
	t.Cleanup(func() { apierrors.SetTypeBaseURL(orig) })

	apierrors.SetTypeBaseURL("https://errors.example.test/problems")
	if got := apierrors.GetTypeBaseURL(); got != "https://errors.example.test/problems" {
		t.Fatalf("GetTypeBaseURL = %q", got)
	}

	p := apierrors.NewProblem(apierrors.ErrorTypeBadRequest, apierrors.CodeInvalidJSON, http.StatusBadRequest, "Bad Request", "bad")
	if p.Type != "https://errors.example.test/problems/bad-request-error" {
		t.Fatalf("problem type = %q", p.Type)
	}
}

// covers: F-errors-019
func TestErrorMapperMapsExceptionsToProblems(t *testing.T) {
	orig := apierrors.GetTypeBaseURL()
	t.Cleanup(func() { apierrors.SetTypeBaseURL(orig) })
	apierrors.SetTypeBaseURL("https://api.example.com/problems")

	mapper := apierrors.NewErrorMapper(nil)
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantTitle  string
	}{
		{"auth_failed", exceptions.NewAuthenticationFailed("bad creds"), 401, apierrors.CodeAuthenticationFailed, "Authentication Failed"},
		{"not_authenticated", exceptions.NewNotAuthenticated(""), 401, apierrors.CodeTokenMissing, "Not Authenticated"},
		{"permission_denied", exceptions.NewPermissionDenied(""), 403, apierrors.CodePermissionDenied, "Permission Denied"},
		{"not_found", exceptions.NewNotFound("missing"), 404, apierrors.CodeNotFound, "Not Found"},
		{"method_not_allowed", exceptions.NewMethodNotAllowed([]string{"GET"}), 405, apierrors.CodeMethodNotAllowed, "Method Not Allowed"},
		{"parse_error", exceptions.NewParseError("bad json"), 400, apierrors.CodeInvalidJSON, "Parse Error"},
		{"not_acceptable", exceptions.NewNotAcceptable(""), 406, apierrors.CodeNotAcceptable, "Not Acceptable"},
		{"unsupported_media_type", exceptions.NewUnsupportedMediaType(""), 415, apierrors.CodeUnsupportedMediaType, "Unsupported Media Type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := mapper.MapError(tc.err, "/x")
			if p.Status != tc.wantStatus {
				t.Fatalf("status = %d, want %d", p.Status, tc.wantStatus)
			}
			if p.Code != tc.wantCode {
				t.Fatalf("code = %q, want %q", p.Code, tc.wantCode)
			}
			if p.Title != tc.wantTitle {
				t.Fatalf("title = %q, want %q", p.Title, tc.wantTitle)
			}
			if p.Instance != "/x" {
				t.Fatalf("instance = %q", p.Instance)
			}
			if p.Type == "" {
				t.Fatalf("type is empty")
			}
		})
	}

	// Throttled carries retry_after_seconds meta.
	th := mapper.MapError(exceptions.NewThrottled("slow down", 5*time.Second), "/t")
	if th.Status != 429 || th.Code != apierrors.CodeRateLimitExceeded {
		t.Fatalf("throttled status/code = %d/%s", th.Status, th.Code)
	}
	if got := th.Meta["retry_after_seconds"]; got != 5 {
		t.Fatalf("retry_after_seconds meta = %v (%T)", got, got)
	}

	// ValidationError maps field errors.
	ve := mapper.MapError(exceptions.NewValidationError(map[string][]string{"email": {"bad"}}), "/v")
	if ve.Status != 400 || ve.Code != apierrors.CodeValidationError {
		t.Fatalf("validation status/code = %d/%s", ve.Status, ve.Code)
	}
	if len(ve.Errors["email"]) != 1 || ve.Errors["email"][0].Message != "bad" {
		t.Fatalf("validation field errors = %+v", ve.Errors)
	}
}

// covers: F-errors-020
func TestValidationErrorConstructors(t *testing.T) {
	ve := apierrors.NewValidationError("nope")
	if ve.Status != http.StatusBadRequest {
		t.Fatalf("status = %d", ve.Status)
	}
	if ve.Code != apierrors.CodeValidationError {
		t.Fatalf("code = %q", ve.Code)
	}
	if ve.Title != "Validation Failed" {
		t.Fatalf("title = %q", ve.Title)
	}
	if ve.Detail != "nope" {
		t.Fatalf("detail = %q", ve.Detail)
	}
	p := ve.ToProblem()
	if p.Status != 400 || p.Code != apierrors.CodeValidationError || p.Detail != "nope" {
		t.Fatalf("problem = %+v", p)
	}

	fieldErr := apierrors.NewFieldValidationError("email", "invalid format", apierrors.CodeInvalidField)
	if fieldErr.Status != 400 {
		t.Fatalf("field status = %d", fieldErr.Status)
	}
	p2 := fieldErr.ToProblem()
	if len(p2.Errors["email"]) != 1 {
		t.Fatalf("field errors = %+v", p2.Errors)
	}
	if p2.Errors["email"][0].Message != "invalid format" || p2.Errors["email"][0].Code != apierrors.CodeInvalidField {
		t.Fatalf("field error = %+v", p2.Errors["email"][0])
	}

	multi := apierrors.NewMultipleFieldValidationError(map[string][]apierrors.FieldError{
		"name": {{Message: "required", Code: apierrors.CodeMissingField}},
		"age":  {{Message: "too small", Code: apierrors.CodeInvalidField}},
	})
	p3 := multi.ToProblem()
	if p3.Errors["name"][0].Message != "required" || p3.Errors["age"][0].Message != "too small" {
		t.Fatalf("multi errors = %+v", p3.Errors)
	}
}

// covers: F-errors-017
func TestValidateFieldAndSchemaRequired(t *testing.T) {
	v := validation.NewValidator()

	// schema_required accepts zero/false for required scalars, rejects nil/empty.
	if err := v.ValidateField(0, "schema_required"); err != nil {
		t.Fatalf("zero int should be accepted by schema_required: %v", err)
	}
	if err := v.ValidateField(false, "schema_required"); err != nil {
		t.Fatalf("false should be accepted by schema_required: %v", err)
	}
	if err := v.ValidateField("", "schema_required"); err == nil {
		t.Fatalf("empty string should be rejected by schema_required")
	}
	if err := v.ValidateField(nil, "schema_required"); err == nil {
		t.Fatalf("nil should be rejected by schema_required")
	}

	// A custom/registered validator runs (email).
	if err := v.ValidateField("not-an-email", "email"); err == nil {
		t.Fatalf("invalid email should fail")
	}
	if err := v.ValidateField("user@example.com", "email"); err != nil {
		t.Fatalf("valid email rejected: %v", err)
	}
}

// covers: F-errors-010
func TestErrorCodeRegistry(t *testing.T) {
	// Common codes are registered in the global registry at init.
	def, ok := apierrors.GetErrorCode(apierrors.CodeValidationError)
	if !ok || def == nil {
		t.Fatalf("validation code not registered")
	}
	if def.HTTPStatus != http.StatusBadRequest {
		t.Fatalf("validation status = %d", def.HTTPStatus)
	}
	if def.Description == "" {
		t.Fatalf("validation description empty")
	}
	if def.Type != apierrors.ErrorTypeValidation {
		t.Fatalf("validation type = %q", def.Type)
	}

	// Register a custom code and retrieve it.
	custom := &apierrors.ErrorCode{
		Code:        "MY_CUSTOM_TEST_ERROR",
		Description: "custom desc",
		HTTPStatus:  http.StatusBadRequest,
		Type:        apierrors.ErrorTypeBadRequest,
	}
	if err := apierrors.RegisterErrorCode(custom); err != nil {
		t.Fatalf("RegisterErrorCode: %v", err)
	}
	got, ok := apierrors.GetErrorCode("MY_CUSTOM_TEST_ERROR")
	if !ok || got == nil || got.Description != "custom desc" {
		t.Fatalf("custom code lookup = %+v ok=%v", got, ok)
	}

	// Registry can be enumerated (documentation/inspection).
	all := apierrors.GetAllErrorCodes()
	if len(all) == 0 {
		t.Fatalf("GetAllErrorCodes returned empty")
	}
	found := false
	for _, d := range all {
		if d.Code == apierrors.CodeValidationError {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("registry missing VALIDATION_ERROR among %d entries", len(all))
	}
}
