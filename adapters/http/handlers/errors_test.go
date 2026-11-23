package handlers

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appanalytics "openload-backend/app/analytics"
	domanalytics "openload-backend/core/analytics"
	domdataset "openload-backend/core/dataset"
	domproj "openload-backend/core/project"
)

func testWriteError(t *testing.T, err error) *http.Response {
	t.Helper()
	app := fiber.New()
	app.Get("/test", func(c fiber.Ctx) error {
		return WriteError(c, err)
	})
	req := httptest.NewRequest("GET", "/test", nil)
	resp, e := app.Test(req)
	require.NoError(t, e)
	return resp
}

func TestWriteError_RunValidationError_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, appanalytics.RunValidationError{})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_ProjectValidationError_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domproj.ValidationError{Detail: "iid required"})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_ProjectNotFound_Returns404(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domproj.ErrNotFound)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWriteError_ServiceNotFound_Returns404(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domproj.ErrServiceNotFound)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWriteError_RunNotFound_Returns404(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domanalytics.ErrRunNotFound)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWriteError_DatasetNotFound_Returns404(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrDatasetNotFound)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestWriteError_InvalidDatasetName_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrInvalidName)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_InvalidRoutes_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrInvalidRoutes)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_InvalidTargetURL_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrInvalidTargetURL)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_InvalidRegex_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrInvalidRegex)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_RepeatCountOutOfRange_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrRepeatCountOutOfRange)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_InvalidBatchArrayPath_Returns400(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrInvalidBatchArrayPath)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWriteError_CorruptData_Returns422(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrCorruptData)
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)
}

func TestWriteError_DatasetNotReady_Returns409(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, domdataset.ErrDatasetNotReady)
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestWriteError_GenericError_Returns500(t *testing.T) {
	t.Parallel()
	resp := testWriteError(t, errors.New("unexpected failure"))
	assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
}

func TestWriteError_Fiber37PreservesRouteParamAndErrorBody(t *testing.T) {
	t.Parallel()
	app := fiber.New()
	app.Get("/api/v1/runs/:run_id", func(c fiber.Ctx) error {
		assert.Equal(t, "run_123", c.Params("run_id"))
		return WriteError(c, domanalytics.ErrRunNotFound)
	})

	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/runs/run_123", nil))
	require.NoError(t, err)
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.JSONEq(t, `{"detail":"Run not found"}`, string(body))
	assert.Equal(t, int64(len(body)), resp.ContentLength)
}
