package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/atlas-panel/atlas/internal/ipc"
)

// Register wires a service manager onto a helper IPC server. The helper
// re-verifies what the panel claims: action requests are refused unless the
// panel marked them as running in root mode (design doc §4).
func Register(s *ipc.Server, m *Manager) {
	s.Register(ipc.TypeServiceList, func(ctx context.Context, _ *ipc.Request) (any, error) {
		units, err := m.List(ctx)
		if err != nil {
			return nil, err
		}
		return ipc.ServiceListResponse{Units: units}, nil
	})

	s.Register(ipc.TypeServiceAction, func(ctx context.Context, req *ipc.Request) (any, error) {
		if !req.RootMode {
			return nil, errors.New("services: root mode required")
		}
		var actionReq ipc.ServiceActionRequest
		if len(req.Payload) > 0 {
			if err := json.Unmarshal(req.Payload, &actionReq); err != nil {
				return nil, fmt.Errorf("services: bad payload: %w", err)
			}
		}
		before, after, err := m.Action(ctx, actionReq.Unit, actionReq.Action)
		if err != nil {
			return nil, err
		}
		_, reversible := InverseAction(actionReq.Action)
		return ipc.ServiceActionResponse{
			Before:     before,
			After:      after,
			Reversible: reversible,
		}, nil
	})
}
