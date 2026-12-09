package project

import (
	"cmp"
	"slices"
	"uuid"
)

type Graph struct {
	projects map[uuid.UUID]*Project
	deps     map[uuid.UUID][]uuid.UUID
}

func NewGraph(projects []*Project) *Graph {
	g := &Graph{
		projects: make(map[uuid.UUID]*Project, len(projects)),
		deps:     make(map[uuid.UUID][]uuid.UUID, len(projects)),
	}
	for _, p := range projects {
		g.projects[p.ID()] = p
	}
	for _, p := range projects {
		for _, dep := range p.DependsOn() {
			if _, ok := g.projects[dep]; ok {
				g.deps[p.ID()] = append(g.deps[p.ID()], dep)
			}
		}
	}
	return g
}

func (g *Graph) SetDependencies(id uuid.UUID, deps []uuid.UUID) error {
	p, ok := g.projects[id]
	if !ok {
		return ErrNotFound
	}
	for _, dep := range deps {
		if _, ok := g.projects[dep]; !ok {
			return ErrUnknownDependency
		}
	}
	unique := g.sortedUnique(deps)
	for _, dep := range unique {
		if path := g.pathBetween(dep, id); path != nil {
			names := []Name{p.Name()}
			for _, step := range path {
				names = append(names, g.projects[step].Name())
			}
			return &CycleError{Names: names}
		}
	}
	g.deps[id] = unique
	p.setDependsOn(unique)
	return nil
}

func (g *Graph) Order() []uuid.UUID {
	pending := make(map[uuid.UUID]int, len(g.projects))
	dependents := make(map[uuid.UUID][]uuid.UUID, len(g.projects))
	var ready []uuid.UUID
	for id := range g.projects {
		pending[id] = len(g.deps[id])
		for _, dep := range g.deps[id] {
			dependents[dep] = append(dependents[dep], id)
		}
		if pending[id] == 0 {
			ready = append(ready, id)
		}
	}
	order := make([]uuid.UUID, 0, len(g.projects))
	for len(ready) > 0 {
		g.sortByName(ready)
		next := ready[0]
		ready = ready[1:]
		order = append(order, next)
		for _, dependent := range dependents[next] {
			pending[dependent]--
			if pending[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}
	return order
}

func (g *Graph) Downstream(id uuid.UUID) []uuid.UUID {
	reached := g.reach(id, g.dependentsOf)
	return g.inOrder(reached)
}

func (g *Graph) Upstream(id uuid.UUID) []uuid.UUID {
	reached := g.reach(id, func(x uuid.UUID) []uuid.UUID { return g.deps[x] })
	return g.inOrder(reached)
}

func (g *Graph) Dependents(id uuid.UUID) []uuid.UUID {
	out := g.dependentsOf(id)
	g.sortByName(out)
	return out
}

func (g *Graph) Plan(initiator uuid.UUID, heads, lastSuccess map[uuid.UUID]string) []uuid.UUID {
	selected := map[uuid.UUID]bool{initiator: true}
	for _, id := range g.Downstream(initiator) {
		selected[id] = true
	}
	for _, id := range g.Upstream(initiator) {
		if lastSuccess[id] != heads[id] {
			selected[id] = true
		}
	}
	return g.inOrder(selected)
}

func (g *Graph) Project(id uuid.UUID) (*Project, bool) {
	p, ok := g.projects[id]
	return p, ok
}

func (g *Graph) dependentsOf(id uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for candidate, deps := range g.deps {
		if slices.Contains(deps, id) {
			out = append(out, candidate)
		}
	}
	return out
}

func (g *Graph) reach(start uuid.UUID, neighbours func(uuid.UUID) []uuid.UUID) map[uuid.UUID]bool {
	reached := map[uuid.UUID]bool{}
	stack := []uuid.UUID{start}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, next := range neighbours(current) {
			if next != start && !reached[next] {
				reached[next] = true
				stack = append(stack, next)
			}
		}
	}
	return reached
}

func (g *Graph) inOrder(set map[uuid.UUID]bool) []uuid.UUID {
	out := []uuid.UUID{}
	for _, id := range g.Order() {
		if set[id] {
			out = append(out, id)
		}
	}
	return out
}

func (g *Graph) pathBetween(from, to uuid.UUID) []uuid.UUID {
	visited := map[uuid.UUID]bool{}
	var walk func(current uuid.UUID) []uuid.UUID
	walk = func(current uuid.UUID) []uuid.UUID {
		if current == to {
			return []uuid.UUID{current}
		}
		if visited[current] {
			return nil
		}
		visited[current] = true
		for _, next := range g.sortedUnique(g.deps[current]) {
			if rest := walk(next); rest != nil {
				return append([]uuid.UUID{current}, rest...)
			}
		}
		return nil
	}
	return walk(from)
}

func (g *Graph) sortedUnique(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	g.sortByName(out)
	return slices.Compact(out)
}

func (g *Graph) sortByName(ids []uuid.UUID) {
	slices.SortFunc(ids, func(a, b uuid.UUID) int {
		return cmp.Or(
			cmp.Compare(g.projects[a].Name().String(), g.projects[b].Name().String()),
			a.Compare(b),
		)
	})
}
