package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kafeiih/vogel/pgxtx"
)

// guardRecorder is a TokenGuardFunc that records every input it sees and
// answers pass.
type guardRecorder struct {
	pass   bool
	inputs []GuardInput
}

func (g *guardRecorder) fn(_ context.Context, _ pgxtx.DBTX, in GuardInput) (bool, error) {
	g.inputs = append(g.inputs, in)
	return g.pass, nil
}

func (g *guardRecorder) last(t *testing.T) GuardInput {
	t.Helper()
	require.NotEmpty(t, g.inputs, "the token guard was never called")
	return g.inputs[len(g.inputs)-1]
}

// branchDecisionDefinition is parallelDefinition whose "legal" branch starts
// with a decision node, so the branch's first route is chosen in the same
// call that opened the branch scope.
func branchDecisionDefinition() Definition {
	return Definition{
		Name:    "contract-branch-decision",
		Version: 1,
		Nodes: []Node{
			{ID: "draft", Start: true},
			{ID: "fork", Kind: NodeParallel, Join: "merge"},
			{ID: "check", Kind: NodeDecision},
			{ID: "legal"},
			{ID: "legal-review"},
			{ID: "finance"},
			{ID: "merge", Kind: NodeJoin},
			{ID: "approved", Terminal: true},
		},
		Transitions: []Transition{
			{From: "draft", To: "fork", Action: "submit"},
			{From: "fork", To: "check", Action: "to-legal"},
			{From: "fork", To: "finance", Action: "to-finance"},
			{From: "check", To: "legal-review", Action: "review", Guard: "branch"},
			{From: "check", To: "legal", Action: "direct"},
			{From: "legal", To: "merge", Action: "clear", Guard: "branch"},
			{From: "legal-review", To: "merge", Action: "clear"},
			{From: "finance", To: "merge", Action: "clear"},
			{From: "merge", To: "approved", Action: "merged"},
		},
	}
}

func TestTokenGuard_DecisionInNewBranchSeesTokenAndUnpersistedScope(t *testing.T) {
	g := &guardRecorder{pass: true}
	e := New(newFakeRepository(), Config{}, testLogger(), WithDefinitions(branchDecisionDefinition()))
	require.NoError(t, e.RegisterTokenGuard("branch", g.fn))
	c := openCase(t, e, "contract-branch-decision")

	move(t, e, c.ID, uuid.Nil, "submit")

	in := g.last(t)
	branch := activeTokens(t, e, c.ID)["legal-review"]
	require.NotEqual(t, uuid.Nil, branch.ID, "the guarded route was taken")
	assert.Equal(t, branch.ID, in.Token.ID)
	assert.Equal(t, branch.ScopeID, in.Token.ScopeID)
	assert.Equal(t, "check", in.Token.Node)
	assert.Equal(t, "check", in.Case.State)
	assert.Equal(t, c.ID, in.Case.ID)

	require.Len(t, in.Scopes, 2, "the branch scope, then the root")
	assert.Equal(t, branch.ScopeID, in.Scopes[0].ID)
	require.NotNil(t, in.Scopes[0].ParentID)
	assert.Equal(t, c.ID, *in.Scopes[0].ParentID)
	assert.Equal(t, "fork", in.Scopes[0].SplitNode)
	assert.Equal(t, "merge", in.Scopes[0].JoinNode)
	assert.Equal(t, ScopeOpen, in.Scopes[0].Status)
	assert.Equal(t, c.ID, in.Scopes[1].ID)
	assert.True(t, in.Scopes[1].IsRoot())
}

func TestTokenGuard_AvailableAndMoveSeeTheBranchToken(t *testing.T) {
	g := &guardRecorder{pass: true}
	e := New(newFakeRepository(), Config{}, testLogger(), WithDefinitions(branchDecisionDefinition()))
	require.NoError(t, e.RegisterTokenGuard("branch", g.fn))
	c := openCase(t, e, "contract-branch-decision")
	g.pass = false // the decision takes "direct" to "legal"
	move(t, e, c.ID, uuid.Nil, "submit")
	legal := activeTokens(t, e, c.ID)["legal"]
	require.NotEqual(t, uuid.Nil, legal.ID)

	g.pass, g.inputs = true, nil
	got, err := e.AvailableFor(context.Background(), nil, c.ID, legal.ID)
	require.NoError(t, err)
	require.Len(t, got, 1)
	in := g.last(t)
	assert.Equal(t, legal.ID, in.Token.ID)
	assert.Equal(t, "legal", in.Token.Node)
	require.Len(t, in.Scopes, 2)
	assert.Equal(t, legal.ScopeID, in.Scopes[0].ID)

	g.inputs = nil
	move(t, e, c.ID, legal.ID, "clear")
	in = g.last(t)
	assert.Equal(t, legal.ID, in.Token.ID)
	assert.Equal(t, legal.ScopeID, in.Token.ScopeID)
	require.Len(t, in.Scopes, 2)
}

func TestTokenGuard_InclusiveSplitSeesArrivingToken(t *testing.T) {
	g := &guardRecorder{pass: true}
	e, _ := tokenEngine(t, Config{}, nil)
	require.NoError(t, e.RegisterTokenGuard("needs-legal", g.fn))
	c := openCase(t, e, "contract-or")

	move(t, e, c.ID, uuid.Nil, "submit")

	in := g.last(t)
	assert.Equal(t, c.ID, in.Token.ID, "the token arriving at the split")
	assert.Equal(t, c.ID, in.Token.ScopeID)
	assert.Equal(t, "pick", in.Token.Node)
	require.Len(t, in.Scopes, 1)
	assert.True(t, in.Scopes[0].IsRoot())
	assert.Contains(t, activeTokens(t, e, c.ID), "legal")
}

func TestTokenGuard_ExpireSeesExpiringToken(t *testing.T) {
	now := time.Date(2026, 10, 30, 9, 0, 0, 0, time.UTC)
	e, _, c := clockEngine(t, &now, func(d *Definition) {
		d.Nodes[1].OnExpire = "reject"          // review
		d.Transitions[2].Guard = "expire-guard" // review -> rejected
	})
	g := &guardRecorder{pass: true}
	require.NoError(t, e.RegisterTokenGuard("expire-guard", g.fn))
	now = now.Add(49 * time.Hour)

	_, err := e.Expire(context.Background(), nil, ExpireInput{CaseID: c.ID, Actor: scheduler})
	require.NoError(t, err)
	in := g.last(t)
	assert.Equal(t, c.ID, in.Token.ID)
	assert.Equal(t, "review", in.Token.Node)
	require.NotNil(t, in.Token.DeadlineAt)
	require.Len(t, in.Scopes, 1)
}

func TestTokenGuard_RejectionAndErrorsBehaveLikeGuardFunc(t *testing.T) {
	e := New(newFakeRepository(), Config{}, testLogger(), WithDefinitions(branchDecisionDefinition()))
	require.NoError(t, e.RegisterTokenGuard("branch", func(context.Context, pgxtx.DBTX, GuardInput) (bool, error) {
		return false, nil
	}))
	c := openCase(t, e, "contract-branch-decision")
	move(t, e, c.ID, uuid.Nil, "submit")
	legal := activeTokens(t, e, c.ID)["legal"]

	_, err := e.MoveDetailed(context.Background(), nil, MoveInput{CaseID: c.ID, TokenID: legal.ID, Action: "clear", ActorID: "u1"})
	require.ErrorIs(t, err, ErrGuardRejected)

	boom := assert.AnError
	require.NoError(t, e.RegisterTokenGuard("branch", func(context.Context, pgxtx.DBTX, GuardInput) (bool, error) {
		return false, boom
	}))
	_, err = e.MoveDetailed(context.Background(), nil, MoveInput{CaseID: c.ID, TokenID: legal.ID, Action: "clear", ActorID: "u1"})
	require.ErrorIs(t, err, boom)
	assert.NotErrorIs(t, err, ErrGuardRejected)
}

func TestTokenGuard_MutatingInputDoesNotChangeTheCase(t *testing.T) {
	e := New(newFakeRepository(), Config{}, testLogger(), WithDefinitions(branchDecisionDefinition()))
	require.NoError(t, e.RegisterTokenGuard("branch", func(_ context.Context, _ pgxtx.DBTX, in GuardInput) (bool, error) {
		*in.Scopes[0].ParentID = uuid.New()
		in.Scopes[0].Status = ScopeCancelled
		in.Token.ScopeID = uuid.New()
		return true, nil
	}))
	c := openCase(t, e, "contract-branch-decision")
	move(t, e, c.ID, uuid.Nil, "submit")

	scopes, err := e.Scopes(context.Background(), nil, c.ID)
	require.NoError(t, err)
	require.Len(t, scopes, 2)
	require.NotNil(t, scopes[1].ParentID)
	assert.Equal(t, c.ID, *scopes[1].ParentID)
	assert.Equal(t, ScopeOpen, scopes[1].Status)
	assert.Equal(t, scopes[1].ID, activeTokens(t, e, c.ID)["legal-review"].ScopeID)
}

func TestTokenGuard_EachGuardCallGetsItsOwnCopy(t *testing.T) {
	e, _ := tokenEngine(t, Config{}, nil)
	var second GuardInput
	require.NoError(t, e.RegisterTokenGuard("needs-legal", func(_ context.Context, _ pgxtx.DBTX, in GuardInput) (bool, error) {
		in.Scopes[0].Status = ScopeCancelled
		in.Token.Node = "tampered"
		return true, nil
	}))
	require.NoError(t, e.RegisterTokenGuard("needs-finance", func(_ context.Context, _ pgxtx.DBTX, in GuardInput) (bool, error) {
		second = in
		return true, nil
	}))
	c := openCase(t, e, "contract-or")

	move(t, e, c.ID, uuid.Nil, "submit")

	require.Len(t, second.Scopes, 1)
	assert.Equal(t, ScopeOpen, second.Scopes[0].Status, "the first guard's change does not reach the second")
	assert.Equal(t, "pick", second.Token.Node)
}

func TestRegisterTokenGuard_ValidatesAndSharesNamesWithRegisterGuard(t *testing.T) {
	e := New(newFakeRepository(), Config{}, testLogger(), WithDefinitions(branchDecisionDefinition()))
	fn := func(context.Context, pgxtx.DBTX, GuardInput) (bool, error) { return true, nil }
	require.Error(t, e.RegisterTokenGuard("", fn))
	require.Error(t, e.RegisterTokenGuard("branch", nil))

	// The last registration under a name wins, whichever kind it is.
	require.NoError(t, e.RegisterTokenGuard("branch", fn))
	require.NoError(t, e.RegisterGuard("branch", alwaysFalseGuard))
	c := openCase(t, e, "contract-branch-decision")
	move(t, e, c.ID, uuid.Nil, "submit")
	assert.Contains(t, activeTokens(t, e, c.ID), "legal", "the plain guard replaced the token guard")
}

func TestScopes_ListsEveryScopeWithItsStatus(t *testing.T) {
	e, repo := tokenEngine(t, Config{}, nil)
	c := openCase(t, e, "contract-nested")

	scopes, err := e.Scopes(context.Background(), nil, c.ID)
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	assert.Equal(t, c.ID, scopes[0].ID)
	assert.True(t, scopes[0].IsRoot())
	assert.Equal(t, ScopeOpen, scopes[0].Status)

	move(t, e, c.ID, uuid.Nil, "submit")
	tokens := activeTokens(t, e, c.ID)
	scopes, err = e.Scopes(context.Background(), nil, c.ID)
	require.NoError(t, err)
	require.Len(t, scopes, 3, "root, outer block, inner block")
	assert.Equal(t, c.ID, scopes[0].ID, "ordered by OpenedSeq: the root first")
	outer, inner := scopes[1], scopes[2]
	assert.Equal(t, "fork", outer.SplitNode)
	assert.Equal(t, "merge", outer.JoinNode)
	require.NotNil(t, outer.ParentID)
	assert.Equal(t, c.ID, *outer.ParentID)
	assert.Equal(t, "fork2", inner.SplitNode)
	assert.Equal(t, "merge2", inner.JoinNode)
	require.NotNil(t, inner.ParentID)
	assert.Equal(t, outer.ID, *inner.ParentID)
	assert.Equal(t, inner.ID, tokens["contracts"].ScopeID)
	assert.Equal(t, outer.ID, tokens["finance"].ScopeID)

	move(t, e, c.ID, tokens["contracts"].ID, "clear")
	move(t, e, c.ID, tokens["compliance"].ID, "clear")
	scopes, err = e.Scopes(context.Background(), nil, c.ID)
	require.NoError(t, err)
	assert.Equal(t, ScopeJoined, scopes[2].Status)
	assert.NotZero(t, scopes[2].ClosedSeq)
	assert.Equal(t, ScopeOpen, scopes[1].Status)

	ancestry := ScopeAncestry(scopes, inner.ID)
	require.Len(t, ancestry, 3)
	assert.Equal(t, []uuid.UUID{inner.ID, outer.ID, c.ID}, []uuid.UUID{ancestry[0].ID, ancestry[1].ID, ancestry[2].ID})
	assertInvariants(t, e, repo, c.ID)

	_, err = e.Scopes(context.Background(), nil, uuid.New())
	require.ErrorIs(t, err, ErrCaseNotFound)
}

func TestScopeAncestry(t *testing.T) {
	root := Scope{ID: uuid.New()}
	childParent := root.ID
	child := Scope{ID: uuid.New(), ParentID: &childParent}
	orphanParent := uuid.New()
	orphan := Scope{ID: uuid.New(), ParentID: &orphanParent}
	scopes := []Scope{child, orphan, root}

	assert.Nil(t, ScopeAncestry(scopes, uuid.New()), "an unknown scope has no ancestry")

	got := ScopeAncestry(scopes, child.ID)
	require.Len(t, got, 2)
	assert.Equal(t, child.ID, got[0].ID)
	assert.Equal(t, root.ID, got[1].ID)
	*got[0].ParentID = uuid.New()
	assert.Equal(t, root.ID, *child.ParentID, "the result does not alias the input")

	got = ScopeAncestry(scopes, orphan.ID)
	require.Len(t, got, 1, "the walk stops at a parent missing from scopes")

	loopA, loopB := Scope{ID: uuid.New()}, Scope{ID: uuid.New()}
	loopA.ParentID, loopB.ParentID = &loopB.ID, &loopA.ID
	got = ScopeAncestry([]Scope{loopA, loopB}, loopA.ID)
	assert.Len(t, got, 2, "a cycle ends the walk instead of looping")
}
