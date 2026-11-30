package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/kafeiih/vogel/pgxtx"
)

// maxGatewaySteps bounds how many splits and joins one call may pass through.
// Definition.Validate rejects every gateway-only cycle, so a validated
// Definition never comes close; like maxDecisionHops it only defends against
// a Definition that reached the engine without going through Validate.
const maxGatewaySteps = 256

// caseRun is one engine call's working copy of a case: the case row, its
// tokens and scopes, and the events the call plans to append. Every change
// is made in memory first; persist writes them only once planning succeeded,
// so a call that fails while planning leaves the case and its history
// untouched.
type caseRun struct {
	c      *Case
	d      Definition
	tokens []*Token
	scopes []*Scope
	// created and changed mark the tokens and scopes persist must insert or
	// update, by ID.
	created map[uuid.UUID]bool
	changed map[uuid.UUID]bool

	now   time.Time
	actor Actor
	// baseSeq is c.LastSeq as read; events get baseSeq+1, baseSeq+2, ...
	baseSeq      int64
	events       []Event
	joined       []JoinRecord
	gatewaySteps int
	// joinResults holds, by the token a policy join created in this call, the
	// round guards read through Case.JoinResult while that token routes.
	joinResults map[uuid.UUID]*JoinResult
	// history is the case's stored history, read at most once per call and only
	// for a node that declares a Node.AssignRule (see fullHistory).
	history     []Event
	historyRead bool
}

// loadRun reads c's tokens and scopes. An open case stored without any token
// fails with ErrCaseWithoutTokens.
func (e *Engine) loadRun(ctx context.Context, db pgxtx.DBTX, c *Case, d Definition) (*caseRun, error) {
	tokens, err := e.repo.ListTokens(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	scopes, err := e.repo.ListScopes(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	run := &caseRun{
		c: c, d: d,
		created: make(map[uuid.UUID]bool),
		changed: make(map[uuid.UUID]bool),
		baseSeq: c.LastSeq,
	}
	for i := range scopes {
		run.scopes = append(run.scopes, &scopes[i])
	}
	for i := range tokens {
		run.tokens = append(run.tokens, &tokens[i])
	}
	if len(tokens) == 0 && c.Status == StatusOpen {
		return nil, fmt.Errorf("%w: case %s", ErrCaseWithoutTokens, c.ID)
	}
	run.fillEligibility()
	return run, nil
}

// fillEligibility sets the stored eligibility of every active token that has
// none while its node declares one: tokens migration 008 materialized, whose
// eligibility only the Definition knows. The next write of the case persists
// it (see Engine.RefreshEligibility).
func (r *caseRun) fillEligibility() {
	for _, t := range r.tokens {
		if t.Status != TokenActive || !t.Eligible.IsZero() {
			continue
		}
		if n, ok := r.d.Node(t.Node); ok && !n.Eligible.IsZero() {
			t.Eligible = resolvedEligibility(n, r.c.Unit)
			r.touch(t.ID)
		}
	}
}

// resolvedEligibility is n's eligibility with ResolveUnit applied against the
// case's unit, or the zero Eligibility when n declares none.
func resolvedEligibility(n Node, caseUnit string) Eligibility {
	if n.Eligible.IsZero() {
		return Eligibility{}
	}
	return Eligibility{Position: n.Eligible.Position, Unit: n.Eligible.ResolveUnit(caseUnit)}
}

// begin starts planning writes made at now by actor.
func (r *caseRun) begin(now time.Time, actor Actor) {
	r.now, r.actor = now, actor
}

func (r *caseRun) scope(id uuid.UUID) *Scope {
	for _, s := range r.scopes {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (r *caseRun) token(id uuid.UUID) *Token {
	for _, t := range r.tokens {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// active returns the active tokens, in EnteredSeq order.
func (r *caseRun) active() []*Token {
	var out []*Token
	for _, t := range r.tokens {
		if t.Status == TokenActive {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].EnteredSeq < out[j].EnteredSeq })
	return out
}

// pick returns the active token id names; uuid.Nil names the case's only
// active token. It fails with ErrTokenRequired when id is nil and several
// tokens are active, and ErrTokenNotFound when no active token matches.
func (r *caseRun) pick(id uuid.UUID) (*Token, error) {
	active := r.active()
	if id == uuid.Nil {
		switch len(active) {
		case 1:
			return active[0], nil
		case 0:
			return nil, ErrTokenNotFound
		default:
			return nil, ErrTokenRequired
		}
	}
	for _, t := range active {
		if t.ID == id {
			return t, nil
		}
	}
	return nil, fmt.Errorf("%w: token %s", ErrTokenNotFound, id)
}

// snapshot is the Case a guard sees while tok is evaluated: the case with
// State, AssignedTo and DeadlineAt taken from tok and State set to node, and
// JoinResult set when tok is the token a policy join created in this call.
func (r *caseRun) snapshot(tok *Token, node string) Case {
	c := *r.c
	c.State = node
	c.AssignedTo = tok.AssignedTo
	c.DeadlineAt = tok.DeadlineAt
	c.JoinResult = r.joinResults[tok.ID]
	return c
}

func (r *caseRun) addToken(t *Token) {
	r.tokens = append(r.tokens, t)
	r.created[t.ID] = true
}

func (r *caseRun) touch(id uuid.UUID) {
	if !r.created[id] {
		r.changed[id] = true
	}
}

// emit plans evt as the call's next event and returns its Seq. It writes
// evt.Seq, evt.OccurredAt and evt.Actor into the caller's evt before copying
// it into the plan, so the caller sees the assigned values; later changes to
// evt do not reach the planned copy.
func (r *caseRun) emit(evt *Event) int64 {
	evt.Seq = r.baseSeq + int64(len(r.events)) + 1
	evt.OccurredAt = r.now
	evt.Actor = r.actor
	r.events = append(r.events, *evt)
	return evt.Seq
}

// end marks tok as no longer live, ended by the event at seq.
func (r *caseRun) end(tok *Token, status TokenStatus, seq int64) {
	now := r.now
	tok.Status = status
	tok.EndedSeq = seq
	tok.EndedAt = &now
	tok.AssignedTo = ""
	tok.DeadlineAt = nil
	tok.ExpiredDeadline = nil
	r.touch(tok.ID)
}

// route moves tok from its node along tr and keeps routing automatically —
// through decision nodes, splits and joins — until tok rests on a task node,
// waits at a join, is consumed by a split, or closes the case. comment goes
// on the first hop only.
func (e *Engine) route(ctx context.Context, db pgxtx.DBTX, run *caseRun, tok *Token, tr Transition, comment string) error {
	hops := 0
	for {
		next, ok := run.d.Node(tr.To)
		if !ok {
			return fmt.Errorf("transition %q: destination node %q not found in definition %q", tr.Action, tr.To, run.d.Key())
		}
		hop := len(run.events)
		seq := run.emit(&Event{
			Kind: EventMoved, TokenID: tok.ID, ScopeID: tok.ScopeID,
			FromState: tok.Node, ToState: next.ID, Action: tr.Action, Comment: comment,
		})
		hops++
		comment = ""
		tok.Node = next.ID
		tok.EnteredSeq, tok.EnteredAt = seq, run.now
		tok.AssignedTo, tok.DeadlineAt, tok.ExpiredDeadline, tok.Eligible = "", nil, nil, Eligibility{}
		run.touch(tok.ID)

		switch {
		case next.Kind == NodeDecision:
			if hops >= maxDecisionHops {
				return ErrTooManyDecisionHops
			}
			route, err := e.resolveRoute(ctx, db, run.d.TransitionsFrom(next.ID), run, tok, next.ID)
			if err != nil {
				return err
			}
			tr = route
		case next.Kind.IsSplit():
			return e.split(ctx, db, run, tok, next)
		case next.Kind == NodeJoin:
			return e.arrive(ctx, db, run, tok, next, tr.Outcome)
		case next.Terminal:
			return run.closeCase(tok, next, tr.Action)
		default:
			tok.Status = TokenActive
			tok.Eligible = resolvedEligibility(next, run.c.Unit)
			deadline, err := e.deadlineFor(ctx, next, run.now, *run.c, *tok)
			if err != nil {
				return err
			}
			tok.DeadlineAt = deadline
			// The hop that leaves tok here records the deadline it entered
			// with, so replaying the history rebuilds it (Event.DeadlineAt).
			run.events[hop].DeadlineAt = copyTime(deadline)
			return e.applyAssignRule(ctx, db, run, tok, next)
		}
	}
}

// gatewayStep counts one split or join against maxGatewaySteps.
func (r *caseRun) gatewayStep() error {
	r.gatewaySteps++
	if r.gatewaySteps > maxGatewaySteps {
		return fmt.Errorf("%w: more than %d splits and joins in one call", ErrTooManyDecisionHops, maxGatewaySteps)
	}
	return nil
}

// split consumes tok at the split node, opens a scope for the routes it takes
// and routes one new token along each of them.
func (e *Engine) split(ctx context.Context, db pgxtx.DBTX, run *caseRun, tok *Token, node Node) error {
	if err := run.gatewayStep(); err != nil {
		return err
	}
	routes := run.d.TransitionsFrom(node.ID)
	var taken []Transition
	if node.Kind == NodeParallel {
		taken = routes
	} else {
		var fallback []Transition
		for i := range routes {
			r := &routes[i]
			if r.Guard == "" {
				fallback = append(fallback, *r)
				continue
			}
			fn, err := e.lookupGuard(r.Guard)
			if err != nil {
				return err
			}
			ok, err := fn(ctx, db, run.guardInput(tok, node.ID))
			if err != nil {
				return fmt.Errorf("inclusive split %q: route %q: guard %q: %w", node.ID, r.Action, r.Guard, err)
			}
			if ok {
				taken = append(taken, *r)
			}
		}
		if len(taken) == 0 {
			taken = fallback
		}
	}
	if len(taken) == 0 {
		return fmt.Errorf("split %q: %w", node.ID, ErrNoRoute)
	}

	parent := tok.ScopeID
	scope := &Scope{
		ID: uuid.New(), CaseID: run.c.ID, ParentID: &parent,
		SplitNode: node.ID, JoinNode: node.Join, Expected: len(taken), Status: ScopeOpen,
		SplitToken: tok.ID,
	}
	branches := make([]*Token, len(taken))
	ids := make([]uuid.UUID, len(taken))
	for i := range taken {
		branches[i] = &Token{ID: uuid.New(), CaseID: run.c.ID, ScopeID: scope.ID, Node: node.ID, Status: TokenActive}
		ids[i] = branches[i].ID
	}
	detail, err := marshalDetail(SplitDetail{Scope: scope.ID, SplitNode: node.ID, Tokens: ids})
	if err != nil {
		return err
	}
	seq := run.emit(&Event{
		Kind: EventSplit, TokenID: tok.ID, ScopeID: tok.ScopeID,
		FromState: node.ID, ToState: node.ID, Detail: detail,
	})
	run.end(tok, TokenConsumed, seq)
	scope.OpenedSeq = seq
	run.scopes = append(run.scopes, scope)
	run.created[scope.ID] = true

	for i, b := range branches {
		run.addToken(b)
		if err := e.route(ctx, db, run, b, taken[i], ""); err != nil {
			return err
		}
	}
	return nil
}

// arrive parks tok at its scope's join, recording what it answered when the
// join has a policy, and fires the join when it completes.
func (e *Engine) arrive(ctx context.Context, db pgxtx.DBTX, run *caseRun, tok *Token, node Node, outcome Outcome) error {
	scope := run.scope(tok.ScopeID)
	if scope == nil || scope.JoinNode != node.ID {
		return fmt.Errorf("token %s arrived at join %q outside its block", tok.ID, node.ID)
	}
	tok.Status = TokenWaiting
	tok.Outcome = outcome
	var detail json.RawMessage
	if outcome != "" {
		var err error
		if detail, err = marshalDetail(WaitingDetail{Outcome: outcome}); err != nil {
			return err
		}
	}
	run.emit(&Event{
		Kind: EventWaiting, TokenID: tok.ID, ScopeID: tok.ScopeID,
		FromState: node.ID, ToState: node.ID, Detail: detail,
	})
	return e.tryJoin(ctx, db, run, scope)
}

// tryJoin fires scope's join once every token it expects is waiting or
// cancelled and at least one is waiting, or as soon as the join's policy closes
// the round (see JoinPolicy): it cancels what a policy left pending, consumes
// the waiting tokens, marks the scope joined, asks Config.JoinCheck, and routes
// one new token in the parent scope along the join's outgoing transition.
func (e *Engine) tryJoin(ctx context.Context, db pgxtx.DBTX, run *caseRun, scope *Scope) error {
	if scope.Status != ScopeOpen {
		return nil
	}
	join, ok := run.d.Node(scope.JoinNode)
	policy := join.JoinPolicy
	var waiting []*Token
	tally := roundTally{expected: scope.Expected}
	for _, t := range run.tokens {
		if t.ScopeID != scope.ID {
			continue
		}
		switch t.Status {
		case TokenWaiting:
			waiting = append(waiting, t)
			switch {
			case t.Outcome == OutcomeApproved:
				tally.approved++
			case t.Outcome == OutcomeRejected:
				tally.rejected++
			case policy != "":
				// A vote this call cannot read must never pass as an approval.
				return fmt.Errorf("%w: token %s waits at join %q with outcome %q", ErrInvalidOutcome, t.ID, join.ID, t.Outcome)
			}
		case TokenCancelled:
			tally.cancelled++
		case TokenActive, TokenConsumed:
			// Still on its way, or a nested split consumed it: not arrived.
		}
	}
	var verdict Outcome
	if policy == "" {
		if len(waiting) == 0 || len(waiting)+tally.cancelled != scope.Expected {
			return nil
		}
	} else {
		var closes bool
		if closes, verdict = policy.closes(tally); !closes {
			return nil
		}
	}
	if err := run.gatewayStep(); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("join node %q not found in definition %q", scope.JoinNode, run.d.Key())
	}
	out := run.d.TransitionsFrom(join.ID)
	if len(out) != 1 {
		return fmt.Errorf("join node %q: has %d outgoing transitions, want 1", join.ID, len(out))
	}

	var branches []BranchResult
	var nested []*Scope
	if policy != "" {
		var err error
		if branches, nested, err = run.closeBranches(scope, policy); err != nil {
			return err
		}
	}
	next := &Token{ID: uuid.New(), CaseID: run.c.ID, ScopeID: *scope.ParentID, Node: join.ID, Status: TokenActive}
	ids := make([]uuid.UUID, len(waiting))
	for i, t := range waiting {
		ids[i] = t.ID
	}
	detail, err := marshalDetail(JoinDetail{Scope: scope.ID, JoinNode: join.ID, Tokens: ids, Policy: policy, Verdict: verdict, Branches: branches})
	if err != nil {
		return err
	}
	seq := run.emit(&Event{
		Kind: EventJoined, TokenID: next.ID, ScopeID: scope.ID,
		FromState: join.ID, ToState: join.ID, Detail: detail,
	})
	rec := JoinRecord{Tokens: make([]Token, len(waiting)), Verdict: verdict, Branches: branches}
	for i, t := range waiting {
		run.end(t, TokenConsumed, seq)
		rec.Tokens[i] = *t
	}
	for _, s := range nested {
		s.Status = ScopeCancelled
		s.ClosedSeq = seq
		run.touch(s.ID)
	}
	scope.Status = ScopeJoined
	scope.ClosedSeq = seq
	scope.JoinToken = next.ID
	run.touch(scope.ID)
	rec.Scope = *scope

	if e.joinCheck != nil {
		if err := e.joinCheck(ctx, db, rec); err != nil {
			return fmt.Errorf("%w: %w", ErrJoinRejected, err)
		}
	}
	run.joined = append(run.joined, rec)
	run.addToken(next)
	if policy != "" {
		run.noteJoinResult(next.ID, scope, policy, verdict, seq, branches)
	}
	return e.route(ctx, db, run, next, out[0], "")
}

// noteJoinResult keeps the closed round for the guards that route token next.
func (r *caseRun) noteJoinResult(next uuid.UUID, scope *Scope, policy JoinPolicy, verdict Outcome, seq int64, branches []BranchResult) {
	result := &JoinResult{Scope: scope.ID, JoinNode: scope.JoinNode, Policy: policy, Verdict: verdict, Seq: seq, Branches: make([]JoinBranch, len(branches))}
	for i, b := range branches {
		result.Branches[i].BranchResult = b
	}
	if r.joinResults == nil {
		r.joinResults = make(map[uuid.UUID]*JoinResult)
	}
	r.joinResults[next] = result
}

// closeCase consumes tok on the terminal node, closes the root scope and the
// case, and plans the EventClosed, whose Action is the last hop's.
func (r *caseRun) closeCase(tok *Token, node Node, action string) error {
	if tok.ScopeID != r.c.ID {
		return fmt.Errorf("token %s reached terminal node %q inside a block", tok.ID, node.ID)
	}
	seq := r.emit(&Event{
		Kind: EventClosed, TokenID: tok.ID, ScopeID: tok.ScopeID,
		FromState: node.ID, ToState: node.ID, Action: action,
	})
	r.end(tok, TokenConsumed, seq)
	if root := r.scope(r.c.ID); root != nil {
		root.Status = ScopeClosed
		root.ClosedSeq = seq
		r.touch(root.ID)
	}
	now := r.now
	r.c.Status = StatusClosed
	r.c.ClosedAt = &now
	r.c.State = node.ID
	return nil
}

// project sets the case's State, AssignedTo and DeadlineAt from its tokens
// while it is open: the only active token's node and assignee (empty with
// several), and the earliest active deadline. A closed or cancelled case
// keeps its State and has neither assignee nor deadline.
func (r *caseRun) project() {
	c := r.c
	if c.Status != StatusOpen {
		c.AssignedTo = ""
		c.DeadlineAt = nil
		return
	}
	active := r.active()
	c.State, c.AssignedTo, c.DeadlineAt = "", "", nil
	if len(active) == 1 {
		c.State = active[0].Node
		c.AssignedTo = active[0].AssignedTo
	}
	for _, t := range active {
		if t.DeadlineAt != nil && (c.DeadlineAt == nil || t.DeadlineAt.Before(*c.DeadlineAt)) {
			d := *t.DeadlineAt
			c.DeadlineAt = &d
		}
	}
}

// persist writes the run: the case through Repository.Update (the
// compare-and-swap that serializes every writer of the case), then the
// created and changed scopes and tokens, then the planned events in Seq
// order. It returns the events as appended.
func (e *Engine) persist(ctx context.Context, db pgxtx.DBTX, run *caseRun) ([]Event, error) {
	run.project()
	run.c.LastSeq = run.baseSeq + int64(len(run.events))
	if err := e.repo.Update(ctx, db, run.c, run.baseSeq); err != nil {
		return nil, err
	}
	if err := e.writeState(ctx, db, run); err != nil {
		return nil, err
	}
	appended := make([]Event, 0, len(run.events))
	for i := range run.events {
		evt, err := e.appendEvent(ctx, db, run.c, &run.events[i])
		if err != nil {
			return nil, fmt.Errorf("append %s event: %w", run.events[i].Kind, err)
		}
		appended = append(appended, evt)
	}
	return appended, nil
}

// writeState inserts the created and updates the changed scopes, then tokens
// (a token references its scope).
func (e *Engine) writeState(ctx context.Context, db pgxtx.DBTX, run *caseRun) error {
	for _, s := range run.scopes {
		switch {
		case run.created[s.ID]:
			if err := e.repo.CreateScope(ctx, db, s); err != nil {
				return fmt.Errorf("create scope: %w", err)
			}
		case run.changed[s.ID]:
			if err := e.repo.UpdateScope(ctx, db, s); err != nil {
				return fmt.Errorf("update scope: %w", err)
			}
		}
	}
	for _, t := range run.tokens {
		switch {
		case run.created[t.ID]:
			if err := e.repo.CreateToken(ctx, db, t); err != nil {
				return fmt.Errorf("create token: %w", err)
			}
		case run.changed[t.ID]:
			if err := e.repo.UpdateToken(ctx, db, t); err != nil {
				return fmt.Errorf("update token: %w", err)
			}
		}
	}
	return nil
}

// cancelDetail encodes reason as a CancelDetail.
func cancelDetail(reason string) (json.RawMessage, error) {
	return marshalDetail(CancelDetail{Reason: reason})
}

// copyTime returns a copy of t, or nil, so a planned event never shares a
// deadline with the token it was taken from.
func copyTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}
