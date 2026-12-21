// Package proxygraph checks the directed dependencies between proxies and groups.
package proxygraph

import (
	"fmt"
	"slices"
	"strings"
)

// Cycle is a closed path. The first and last names are the same.
type Cycle []string

func (c Cycle) Error() string {
	return "代理链循环引用: " + strings.Join(c, " → ")
}

type Graph struct {
	edges   map[string][]string
	reverse map[string][]string
	order   []string
}

func New() *Graph {
	return &Graph{edges: make(map[string][]string), reverse: make(map[string][]string)}
}

func (g *Graph) Add(from, to string) {
	if _, exists := g.edges[from]; !exists {
		g.order = append(g.order, from)
		g.edges[from] = nil
	}
	if to != "" {
		g.edges[from] = append(g.edges[from], to)
		g.reverse[to] = append(g.reverse[to], from)
	}
}

func (g *Graph) Check() error {
	const complete = -1
	positions := make(map[string]int, len(g.order))
	var path []string
	var visit func(string) error
	visit = func(name string) error {
		if pos := positions[name]; pos != 0 {
			if pos == complete {
				return nil
			}
			return Cycle(append(slices.Clone(path[pos-1:]), name))
		}
		path = append(path, name)
		positions[name] = len(path)
		for _, next := range g.edges[name] {
			if err := visit(next); err != nil {
				return err
			}
		}
		path = path[:len(path)-1]
		positions[name] = complete
		return nil
	}
	for _, name := range g.order {
		if err := visit(name); err != nil {
			return err
		}
	}
	return nil
}

// PathsTo returns the next step on one path from each ancestor to target.
func (g *Graph) PathsTo(target string) map[string]string {
	next := map[string]string{target: ""}
	queue := []string{target}
	for i := 0; i < len(queue); i++ {
		for _, parent := range g.reverse[queue[i]] {
			if _, seen := next[parent]; !seen {
				next[parent] = queue[i]
				queue = append(queue, parent)
			}
		}
	}
	return next
}

// Walk visits each dependency of roots once, in depth-first order.
func (g *Graph) Walk(roots []string, visit func(string) error) error {
	visited := make(map[string]bool)
	stack := slices.Clone(roots)
	for len(stack) != 0 {
		name := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[name] {
			continue
		}
		visited[name] = true
		if err := visit(name); err != nil {
			return err
		}
		stack = append(stack, g.edges[name]...)
	}
	return nil
}

func ClosingCycle(group, member string, next map[string]string) Cycle {
	path := Cycle{group, member}
	for member != group {
		member = next[member]
		path = append(path, member)
	}
	return path
}

func Missing(from, to string) error {
	return fmt.Errorf("代理依赖不存在: %s → %s", from, to)
}
