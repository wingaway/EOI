package platform

import (
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

type Platform struct {
	runtime *runtime.Engine
	policy  *governance.Engine
	audit   *governance.AuditLog
	eep     *eep.Service
}

type Request = eep.Request

func New() *Platform {
	rt := runtime.NewEngine()
	policy := governance.New()
	audit := governance.NewAuditLog()
	return &Platform{runtime: rt, policy: policy, audit: audit, eep: eep.New(rt, policy, audit)}
}

func (p *Platform) Allow(role, permission string) { p.policy.Allow(role, permission) }

func (p *Platform) Load(tenantID string, c *model.Compiled) error {
	return p.runtime.Load(tenantID, c)
}

func (p *Platform) Create(tenantID, entity, id string, attrs map[string]any) (*runtime.Instance, error) {
	return p.runtime.Create(tenantID, entity, id, attrs)
}

func (p *Platform) Get(tenantID, entity, id string) (*runtime.Instance, error) {
	return p.runtime.Get(tenantID, entity, id)
}

func (p *Platform) Version(tenantID, entity string) (string, bool) {
	return p.runtime.Version(tenantID, entity)
}

func (p *Platform) IssueGrant(actor governance.Identity, g eep.Grant) (*eep.Grant, error) {
	return p.eep.IssueGrant(actor, g)
}

func (p *Platform) Execute(req Request) (*eep.Result, error) { return p.eep.Execute(req) }

func (p *Platform) Audit() *governance.AuditLog { return p.audit }

func (p *Platform) Policy() *governance.Engine { return p.policy }
