package workflow

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/kafeiih/vogel/pgxtx"
)

// GuardInput is what a TokenGuardFunc evaluates: the case, the token the
// transition moves, and that token's scope ancestry.
//
// Case is the same snapshot a GuardFunc receives: Case.State is the node
// being evaluated, and AssignedTo, DeadlineAt and JoinResult are the token's.
// Token is the token as it stands at that node (Token.Node equals
// Case.State): at an inclusive split it is the token arriving at the split,
// before the split consumes it.
//
// Scopes is the ancestry of Token.ScopeID, from that scope up to the case's
// root scope: Scopes[0].ID equals Token.ScopeID and the last element is the
// root (Scope.IsRoot). It is read from the engine's working copy of the case,
// so it already holds scopes a split opened earlier in the same call, which
// Engine.Scopes cannot see until that call commits.
//
// Token's other fields are the token's in-flight values at that point of the
// call. Every guard call gets its own copy of every field: changing it changes
// neither the case nor what the next guard sees. GuardInput may grow new
// fields; build it with field names.
type GuardInput struct {
	Case   Case
	Token  Token
	Scopes []Scope
}

// TokenGuardFunc is a GuardFunc that also receives the token the transition
// moves and its scope ancestry (see GuardInput), so a guard evaluated inside a
// parallel branch can read the values that branch wrote. Every rule of
// GuardFunc applies: db is the caller's transaction, database errors must be
// returned, rows must be closed, and the network must not be called. Register
// one with Engine.RegisterTokenGuard.
type TokenGuardFunc func(ctx context.Context, db pgxtx.DBTX, in GuardInput) (bool, error)

// ScopeAncestry returns the scope with ID id followed by its ancestors, up to
// the root, taken from scopes (for example the result of Engine.Scopes). It
// returns nil when id is not in scopes, and stops early at a parent missing
// from scopes or at a cycle. The returned scopes are copies: they share no
// pointer with scopes.
func ScopeAncestry(scopes []Scope, id uuid.UUID) []Scope {
	byID := make(map[uuid.UUID]Scope, len(scopes))
	for _, s := range scopes {
		byID[s.ID] = s
	}
	var out []Scope
	seen := make(map[uuid.UUID]bool, len(scopes))
	for {
		s, ok := byID[id]
		if !ok || seen[id] {
			return out
		}
		seen[id] = true
		out = append(out, cloneScope(s))
		if s.ParentID == nil {
			return out
		}
		id = *s.ParentID
	}
}

// guardInput is the GuardInput for tok evaluated at node.
func (r *caseRun) guardInput(tok *Token, node string) GuardInput {
	scopes := make([]Scope, len(r.scopes))
	for i, s := range r.scopes {
		scopes[i] = *s
	}
	return GuardInput{
		Case:   r.snapshot(tok, node),
		Token:  cloneToken(*tok),
		Scopes: ScopeAncestry(scopes, tok.ScopeID),
	}
}

// cloneScope returns s with its own copy of every pointer field.
func cloneScope(s Scope) Scope {
	if s.ParentID != nil {
		parent := *s.ParentID
		s.ParentID = &parent
	}
	return s
}

// cloneToken returns t with its own copy of every pointer field.
func cloneToken(t Token) Token {
	t.DeadlineAt = cloneTime(t.DeadlineAt)
	t.ExpiredDeadline = cloneTime(t.ExpiredDeadline)
	t.EndedAt = cloneTime(t.EndedAt)
	return t
}

func cloneTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}
