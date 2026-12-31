package service

import (
	"context"
	"errors"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/httpauth"
	"github.com/na0fu3y/ochakai/internal/okf"
	"github.com/na0fu3y/ochakai/internal/store"
)

// approveFixture is the access fixture with its reader left an editor of
// growth/, and an approver beside them (decision 0177).
type approveFixture struct {
	*accessFixture
	approver domain.Actor
	apprCtx  context.Context
}

func newApproveFixture(t *testing.T) *approveFixture {
	t.Helper()
	f := &approveFixture{accessFixture: newAccessFixture(t)}
	f.approver = domain.Actor{Kind: domain.ActorHuman, Name: "sato@example.co.jp"}
	f.apprCtx = httpauth.WithActor(context.Background(), f.approver)
	rules := []domain.AccessRule{
		{Prefix: f.prefix + "/growth", Principal: domain.PrincipalOf(f.reader), MayWrite: true},
		{Prefix: f.prefix + "/sandbox", Principal: domain.PrincipalOf(f.reader), MayVerify: true},
		{Prefix: f.prefix, Principal: domain.PrincipalOf(f.approver), MayVerify: true},
	}
	if _, _, err := f.svc.SetPolicy(f.adminCtx, rules, f.admin, nil); err != nil {
		t.Fatal(err)
	}
	return f
}

// empty replaces the body of a concept as the editor, which voids a
// verification and leaves its row in the ledger.
func (f *approveFixture) empty(t *testing.T, id string) {
	t.Helper()
	d, _, err := okf.Parse([]byte("---\ntype: Metric\ntitle: emptied\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	d.ID = id
	if _, _, err := f.svc.Update(f.readCt, &d.Knowledge, f.reader, nil); err != nil {
		t.Fatalf("an editor editing a verified concept: %v", err)
	}
}

func TestVerifyingTakesItsOwnGrantIntegration(t *testing.T) {
	f := newApproveFixture(t)
	if _, err := f.svc.Verify(f.readCt, f.mine, f.reader, nil); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor verifying returned %v, want ErrForbidden", err)
	}
	if _, err := f.svc.Verify(f.readCt, f.theirs, f.reader, nil); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("verifying outside the scope returned %v, want ErrNotFound", err)
	}
	if _, err := f.svc.Verify(f.apprCtx, f.mine, f.approver, nil); err != nil {
		t.Errorf("an approver verifying: %v", err)
	}
}

// What was never verified is an editor's to delete, with a reason or
// without one; what ever was takes the right to verify, and emptying it
// first is no way around that.
func TestDeletingWhatWasVerifiedTakesVerifyingIntegration(t *testing.T) {
	f := newApproveFixture(t)
	draft := f.prefix + "/growth/draft"
	f.seed(t, draft, "body")
	if err := f.svc.Delete(f.readCt, draft, f.reader, nil, "wrong"); err != nil {
		t.Errorf("an editor rejecting what nobody verified: %v", err)
	}
	if err := f.svc.Purge(f.readCt, draft, f.reader); err != nil {
		t.Errorf("an editor purging what nobody verified: %v", err)
	}

	if _, err := f.svc.Verify(f.apprCtx, f.mine, f.approver, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Delete(f.readCt, f.mine, f.reader, nil, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor deleting a verified concept returned %v, want ErrForbidden", err)
	}
	f.empty(t, f.mine)
	if err := f.svc.Delete(f.readCt, f.mine, f.reader, nil, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor deleting what they emptied returned %v, want ErrForbidden", err)
	}
	if err := f.svc.Delete(f.apprCtx, f.mine, f.approver, nil, "no longer used"); err != nil {
		t.Errorf("an approver deleting it: %v", err)
	}
	if err := f.svc.Purge(f.readCt, f.mine, f.reader); !errors.Is(err, ErrForbidden) {
		t.Errorf("an editor purging what was verified returned %v, want ErrForbidden", err)
	}
	if err := f.svc.Purge(f.apprCtx, f.mine, f.approver); err != nil {
		t.Errorf("an approver purging it: %v", err)
	}
}

// A verification travels with a concept, so moving one is asked at both
// ends: out of growth/ would be a deletion there, and out of sandbox/
// would bring in a verification nobody in growth/ made.
func TestMovingWhatWasVerifiedTakesVerifyingAtBothEndsIntegration(t *testing.T) {
	f := newApproveFixture(t)
	for _, tc := range []struct{ from, to string }{
		{"/growth", "/sandbox"},
		{"/sandbox", "/growth"},
	} {
		from, to := f.prefix+tc.from+"/moving", f.prefix+tc.to+"/moved"
		f.seed(t, from+"/one", "body")
		if _, err := f.svc.Move(f.readCt, from+"/one", from+"/two", f.reader); err != nil {
			t.Errorf("%s: an editor moving what nobody verified: %v", tc.from, err)
		}
		if _, err := f.svc.Verify(f.apprCtx, from+"/two", f.approver, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Move(f.readCt, from+"/two", to+"/two", f.reader); !errors.Is(err, ErrForbidden) {
			t.Errorf("%s to %s returned %v, want ErrForbidden", tc.from, tc.to, err)
		}
		if _, err := f.svc.MovePrefix(f.readCt, from, to, f.reader); !errors.Is(err, ErrForbidden) {
			t.Errorf("the directory %s to %s returned %v, want ErrForbidden", tc.from, tc.to, err)
		}
		if _, err := f.svc.MovePrefix(f.apprCtx, from, to, f.approver); err != nil {
			t.Errorf("an approver moving the directory %s to %s: %v", tc.from, tc.to, err)
		}
	}
}
