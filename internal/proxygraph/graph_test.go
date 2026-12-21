package proxygraph

import (
	"errors"
	"strconv"
	"testing"
)

func TestGraphFindsDeepCycleAndReturnsWholePath(t *testing.T) {
	const size = 5000
	g := New()
	for i := range size - 1 {
		g.Add(strconv.Itoa(i), strconv.Itoa(i+1))
	}
	if err := g.Check(); err != nil {
		t.Fatal(err)
	}
	g.Add(strconv.Itoa(size-1), "1")
	var cycle Cycle
	if err := g.Check(); !errors.As(err, &cycle) || len(cycle) != size || cycle[0] != "1" || cycle[len(cycle)-1] != "1" {
		t.Fatalf("expected %d path entries closing at 1, got %d", size, len(cycle))
	}
}
