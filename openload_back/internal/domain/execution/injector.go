package execution

import (
	"strings"
)

// ApplyInjections returns a copy of the route with variable values substituted into
// path, query, headers, and body based on the route's injection configuration.
// It's the single source of truth for injection logic across HTTP and sequence runners.
func ApplyInjections(route RouteDefinition, vars map[string]string) RouteDefinition {
	if len(route.Injections) == 0 || len(vars) == 0 {
		return route
	}

	for _, inj := range route.Injections {
		value, ok := vars[inj.VarName]
		if !ok {
			continue
		}
		switch inj.Into {
		case InjectionIntoPath:
			key := strings.TrimPrefix(strings.TrimSuffix(inj.Key, "}"), "{")
			route.Path = strings.ReplaceAll(route.Path, "{"+key+"}", value)
		case InjectionIntoQuery:
			newQueryParams := make(map[string]any, len(route.QueryParams)+1)
			for k, v := range route.QueryParams {
				newQueryParams[k] = v
			}
			newQueryParams[inj.Key] = value
			route.QueryParams = newQueryParams
		case InjectionIntoHeader:
			newHeaders := make(map[string]any, len(route.Headers)+1)
			for k, v := range route.Headers {
				newHeaders[k] = v
			}
			newHeaders[inj.Key] = value
			route.Headers = newHeaders
		case InjectionIntoBody:
			newBody := make(map[string]any, len(route.BodyPayload)+1)
			for k, v := range route.BodyPayload {
				newBody[k] = v
			}
			newBody[inj.Key] = value
			route.BodyPayload = newBody
		}
	}
	return route
}
