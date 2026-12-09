package workflow

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
)

// benchBatch is how many cases a benchmark opens before it swaps in a fresh
// fakeRepository. The fake keeps every case, event and token it is given, so
// without the swap its maps would grow with b.N and allocs/op would drift
// with the benchmark's duration. The swap happens outside the timer.
const benchBatch = 512

// benchExternalIDs returns benchBatch fixed-width external IDs, so the key
// length never changes allocs/op.
func benchExternalIDs() []string {
	ids := make([]string, benchBatch)
	for i := range ids {
		ids[i] = fmt.Sprintf("ext-%08d", i)
	}
	return ids
}

// benchEngine returns an Engine over a fresh in-memory fake with the purchase
// definition registered. db is nil, as in the engine tests.
func benchEngine() *Engine {
	return New(newFakeRepository(), Config{}, testLogger(), WithDefinitions(testDefinition()))
}

// BenchmarkEngineOpen measures Engine.Open: actor resolution, definition
// lookup, the case, root scope, root token and opened event writes, and the
// effect dispatch check. It is hot because every workflow case begins with
// it. The numbers include the fake repository (mutex and clones), not a
// database.
func BenchmarkEngineOpen(b *testing.B) {
	ctx := context.Background()
	ids := benchExternalIDs()
	e := benchEngine()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if i == benchBatch {
			b.StopTimer()
			e = benchEngine()
			i = 0
			b.StartTimer()
		}
		if _, err := e.Open(ctx, nil, OpenInput{
			Definition: "purchase", Domain: "d", ExternalID: ids[i], ActorID: "u1",
		}); err != nil {
			b.Fatal(err)
		}
		i++
	}
}

// BenchmarkEngineOpenMove measures Open followed by Move of the draft ->
// review transition: the load of case, definition, tokens and scopes, the
// transition lookup, eligibility check, and the writes of the moved event.
// It is hot because each step of a case runs this path. The numbers include
// Open and the fake repository (mutex and clones), not a database.
func BenchmarkEngineOpenMove(b *testing.B) {
	ctx := context.Background()
	ids := benchExternalIDs()
	e := benchEngine()
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if i == benchBatch {
			b.StopTimer()
			e = benchEngine()
			i = 0
			b.StartTimer()
		}
		c, err := e.Open(ctx, nil, OpenInput{
			Definition: "purchase", Domain: "d", ExternalID: ids[i], ActorID: "u1",
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := e.Move(ctx, nil, MoveInput{CaseID: c.ID, Action: "submit", ActorID: "u1"}); err != nil {
			b.Fatal(err)
		}
		i++
	}
}

// benchChain builds a linear definition of n nodes (n0 start, last terminal)
// with a transition from each node to the next.
func benchChain(n int) Definition {
	d := Definition{Name: "chain", Version: 1}
	for i := range n {
		node := Node{ID: fmt.Sprintf("n%03d", i)}
		switch i {
		case 0:
			node.Start = true
		case n - 1:
			node.Terminal = true
		}
		d.Nodes = append(d.Nodes, node)
		if i < n-1 {
			d.Transitions = append(d.Transitions, Transition{
				From: node.ID, To: fmt.Sprintf("n%03d", i+1), Action: "next",
			})
		}
	}
	return d
}

// BenchmarkDefinition measures the Definition lookups the engine runs per
// call (Node, TransitionsFrom) and Validate, which runs at registration, on
// synthetic linear definitions of 50 and 200 nodes. Node and TransitionsFrom
// are linear scans, so they show how a large flow scales; the target is the
// last node, the worst case.
func BenchmarkDefinition(b *testing.B) {
	for _, n := range []int{50, 200} {
		d := benchChain(n)
		if err := d.Validate(); err != nil {
			b.Fatal(err)
		}
		last := d.Nodes[n-1].ID
		b.Run(fmt.Sprintf("Validate/nodes=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := d.Validate(); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("Node/nodes=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, ok := d.Node(last); !ok {
					b.Fatal("node not found")
				}
			}
		})
		b.Run(fmt.Sprintf("TransitionsFrom/nodes=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if len(d.TransitionsFrom(d.Nodes[n-2].ID)) != 1 {
					b.Fatal("unexpected transitions")
				}
			}
		})
	}
}

// benchScopes builds a chain of depth nested scopes, scopes[0] the root and
// each next one its child, with deterministic IDs.
func benchScopes(depth int) []Scope {
	scopes := make([]Scope, depth)
	for i := range scopes {
		scopes[i] = Scope{ID: uuid.UUID{byte(i + 1)}, Status: ScopeOpen}
		if i > 0 {
			parent := scopes[i-1].ID
			scopes[i].ParentID = &parent
		}
	}
	return scopes
}

// BenchmarkScopeAncestry measures ScopeAncestry from the deepest of 8 nested
// scopes up to the root: an index of the scopes plus a clone per ancestor.
// It is hot because the engine walks it when a token moves inside a split.
func BenchmarkScopeAncestry(b *testing.B) {
	scopes := benchScopes(8)
	leaf := scopes[len(scopes)-1].ID
	b.ReportAllocs()
	for b.Loop() {
		if len(ScopeAncestry(scopes, leaf)) != len(scopes) {
			b.Fatal("unexpected ancestry")
		}
	}
}

// BenchmarkBranchLineage measures BranchLineage for a token in the deepest of
// 8 nested scopes: it indexes every scope of the case and walks up the
// splits. It is hot because token guards read it to see what a branch wrote.
func BenchmarkBranchLineage(b *testing.B) {
	scopes := benchScopes(8)
	tok := Token{ID: uuid.UUID{0xff}, ScopeID: scopes[len(scopes)-1].ID}
	b.ReportAllocs()
	for b.Loop() {
		_ = BranchLineage(scopes, tok)
	}
}
