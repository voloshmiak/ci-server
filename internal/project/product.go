package project

import (
	"time"
	"uuid"
)

type Product struct {
	id        uuid.UUID
	name      Name
	createdAt time.Time
}

type ProductSnapshot struct {
	ID        uuid.UUID
	Name      Name
	CreatedAt time.Time
}

func NewProduct(name Name) *Product {
	return &Product{
		id:        uuid.NewV7(),
		name:      name,
		createdAt: time.Now().UTC(),
	}
}

func RestoreProduct(s ProductSnapshot) *Product {
	return &Product{id: s.ID, name: s.Name, createdAt: s.CreatedAt}
}

func (p *Product) Snapshot() ProductSnapshot {
	return ProductSnapshot{ID: p.id, Name: p.name, CreatedAt: p.createdAt}
}

func (p *Product) ID() uuid.UUID { return p.id }

func (p *Product) Name() Name { return p.name }

func (p *Product) CreatedAt() time.Time { return p.createdAt }
