package identity

import (
	"context"
	"time"
)

const (
	SuperAdmin = "SUPER_ADMIN"
	Admin      = "ADMIN"
	Operator   = "OPERATOR"
	Kiosk      = "KIOSK"
	TV         = "TV"
)

type Principal struct {
	Subject        string    `json:"id"`
	ActorType      string    `json:"actor_type"`
	Role           string    `json:"role,omitempty"`
	DeviceType     string    `json:"device_type,omitempty"`
	BranchID       string    `json:"branch_id,omitempty"`
	Version        int       `json:"-"`
	DeviceRevision string    `json:"-"`
	ExpiresAt      time.Time `json:"-"`
}

type contextKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, p)
}

func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(contextKey{}).(Principal)
	return p, ok
}

func (p Principal) Allows(permission string) bool {
	switch permission {
	case "branch.manage":
		return p.Role == SuperAdmin
	case "user.manage", "service.manage", "counter.manage", "report.read":
		return p.Role == SuperAdmin || p.Role == Admin
	case "ticket.operate", "counter.operate":
		return p.Role == Operator
	case "ticket.create":
		return p.Role == SuperAdmin || p.Role == Admin || p.DeviceType == Kiosk
	case "ticket.read", "ticket.cancel":
		return p.Role == SuperAdmin || p.Role == Admin || p.Role == Operator
	case "service.read":
		return p.Allows("ticket.read") || p.DeviceType == Kiosk
	case "display.read", "realtime.connect":
		return p.Allows("ticket.read") || p.DeviceType == TV
	default:
		return false
	}
}
