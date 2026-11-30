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
// Lineage is BranchLineage of Token over every scope of the case, from the
// same working copy as Scopes: the tokens of Token's own path back to the
// case's first token, and the blocks that path left through a join.
//
// Token's other fields are the token's in-flight values at that point of the
// call. Every guard call gets its own copy of every field: changing it changes
// neither the case nor what the next guard sees. GuardInput may grow new
// fields; build it with field names.
type GuardInput struct {
	Case    Case
	Token   Token
	Scopes  []Scope
	Lineage Lineage
}

// Lineage is a token's path through the parallel blocks of its case (see
// BranchLineage).
//
// Tokens starts with the token itself and walks back, one token per step, to
// the case's first token (whose ID is the case ID): through a split, to the
// token that split consumed (Scope.SplitToken); through a join, to the token
// that entered the joined block (that block's SplitToken). A token keeps its
// ID while it moves inside its scope, so these are every token that carried
// the branch.
//
// Joined lists, in the order the walk met them, the blocks the path left
// through a join, each followed by every scope nested inside it, whatever
// their status: the work of their branches belongs to the path from the join
// on. A block a join policy closed early also lists its cancelled branches'
// scopes; JoinRecord and JoinResult say which branches those were.
//
// Complete reports that the walk reached the case's first token. When it is
// false the walk stopped early and Tokens and Joined hold only what it found
// up to there: a scope missing from the list, a scope without SplitToken, a
// joined block without JoinToken (a scope written before migration 012 by an
// older binary, until its backfill runs again), or a cycle.
//
// What a branch may see is then whatever a token in Tokens wrote, plus
// whatever was written inside a scope in Joined.
type Lineage struct {
	Tokens   []uuid.UUID
	Joined   []uuid.UUID
	Complete bool
}

// BranchLineage returns tok's Lineage over scopes, which must hold every
// scope of tok's case (Engine.Scopes, not an ancestry). It needs tok.ID and
// tok.ScopeID only. The walk stops early, keeping what it found and leaving
// Lineage.Complete false, rather than guess a step it cannot prove.
func BranchLineage(scopes []Scope, tok Token) Lineage {
	byID := make(map[uuid.UUID]Scope, len(scopes))
	byJoin := make(map[uuid.UUID]Scope, len(scopes))
	children := make(map[uuid.UUID][]uuid.UUID, len(scopes))
	// unrecorded holds the scopes with a child block that joined without a
	// JoinToken: a token there may have come from that join, so the walk
	// cannot take it for one its scope's split emitted.
	unrecorded := make(map[uuid.UUID]bool)
	for i := range scopes {
		s := &scopes[i]
		byID[s.ID] = *s
		if s.JoinToken != uuid.Nil {
			byJoin[s.JoinToken] = *s
		}
		if s.ParentID != nil {
			children[*s.ParentID] = append(children[*s.ParentID], s.ID)
			if s.Status == ScopeJoined && s.JoinToken == uuid.Nil {
				unrecorded[*s.ParentID] = true
			}
		}
	}
	out := Lineage{Tokens: []uuid.UUID{tok.ID}}
	seen := map[uuid.UUID]bool{tok.ID: true}
	cur, scope := tok.ID, tok.ScopeID
	for {
		if block, ok := byJoin[cur]; ok {
			// cur left block through its join: continue with the token
			// that entered it, in the same scope as cur.
			if block.SplitToken == uuid.Nil {
				return out
			}
			out.Joined = appendSubtree(out.Joined, children, block.ID)
			cur = block.SplitToken
		} else {
			// cur was emitted by its scope's split (or, in the root scope,
			// is the case's first token): continue with the token that
			// split consumed, in the parent scope.
			s, ok := byID[scope]
			if !ok || unrecorded[scope] {
				return out
			}
			if s.ParentID == nil {
				out.Complete = cur == s.ID
				return out
			}
			if s.SplitToken == uuid.Nil {
				return out
			}
			cur, scope = s.SplitToken, *s.ParentID
		}
		if seen[cur] {
			return out
		}
		seen[cur] = true
		out.Tokens = append(out.Tokens, cur)
	}
}

// appendSubtree appends id and every scope nested under it, breadth first.
func appendSubtree(out []uuid.UUID, children map[uuid.UUID][]uuid.UUID, id uuid.UUID) []uuid.UUID {
	queue := []uuid.UUID{id}
	seen := map[uuid.UUID]bool{id: true}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		out = append(out, next)
		for _, c := range children[next] {
			if !seen[c] {
				seen[c] = true
				queue = append(queue, c)
			}
		}
	}
	return out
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
	for i := range scopes {
		byID[scopes[i].ID] = scopes[i]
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
		Case:    r.snapshot(tok, node),
		Token:   cloneToken(*tok),
		Scopes:  ScopeAncestry(scopes, tok.ScopeID),
		Lineage: BranchLineage(scopes, *tok),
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
