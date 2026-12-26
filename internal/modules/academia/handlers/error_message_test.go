package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/noirrs/fortis-one-backend/internal/core/server"
	errs "github.com/noirrs/fortis-one-backend/internal/shared/types/errors"
)

// Authed-endpoint 400s must carry the real validation message (which names the
// failing field), not a generic "invalid input".
func TestWriteServiceError_InvalidInput_SurfacesFieldMessage(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: server.DefaultErrorHandler})
	h := &Handler{}
	app.Get("/x", func(c fiber.Ctx) error {
		return h.writeServiceError(c, fmt.Errorf("status %q: %w", "enrolled", errs.ErrInvalidInput))
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/x", nil))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status: got %d want 400", resp.StatusCode)
	}
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if !strings.Contains(body["error"], "status") {
		t.Errorf("400 body must name the field, got %q", body["error"])
	}
}
