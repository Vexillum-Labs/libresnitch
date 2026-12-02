package firewall

type Action int

const (
	ActionAllow Action = iota
	ActionDeny
)

type Firewall interface {
	Init() error
	Enable() error
	Disable() error
	Apply(action Action, chain string, rule string) error
	Destroy() error
	Name() string
}
