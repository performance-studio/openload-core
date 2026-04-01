package execution

import (
	domexec "openload-backend/internal/domain/execution"
)

// Registry maps protocol names to Runner implementations.
// Add a new protocol by registering it: registry.Register("graphql", &GraphQLRunner{})
type Registry struct {
	runners map[string]domexec.Runner
}

func NewRegistry() *Registry {
	return &Registry{
		runners: make(map[string]domexec.Runner),
	}
}

func (r *Registry) Register(protocol string, runner domexec.Runner) {
	r.runners[protocol] = runner
}

func (r *Registry) Get(protocol string) (domexec.Runner, bool) {
	runner, ok := r.runners[protocol]
	return runner, ok
}
