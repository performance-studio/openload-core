package analytics

import (
	"testing"

	infraexec "openload-backend/adapters/execution"
	domanalytics "openload-backend/core/analytics"

	"github.com/stretchr/testify/require"
)

func TestCreateRunIsIdempotent(t *testing.T) {
	repo := &analyticsRepoStub{}
	usecase := New(repo, &timeSeriesRepoStub{}, infraexec.NewRegistry(), infraexec.NewRunContextManager(),
		infraexec.NewProgressRegistry(), nil, domanalytics.NoopArchiver{})
	request := buildValidRequest()

	first, created, err := usecase.CreateRun(request, "pipeline-123")
	require.NoError(t, err)
	require.True(t, created)
	second, created, err := usecase.CreateRun(request, "pipeline-123")
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.RunID, second.RunID)
}

func TestCreateRunValidatesIdempotencyKey(t *testing.T) {
	usecase := New(&analyticsRepoStub{}, &timeSeriesRepoStub{}, infraexec.NewRegistry(), infraexec.NewRunContextManager(),
		infraexec.NewProgressRegistry(), nil, domanalytics.NoopArchiver{})
	_, _, err := usecase.CreateRun(buildValidRequest(), "")
	require.ErrorContains(t, err, "idempotency key is required")
}
