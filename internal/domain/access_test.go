package domain

import (
	"encoding/json"
	"testing"
)

// A document written before may_verify existed keeps its meaning: writing
// was verifying too (decision 0177).
func TestAnAccessRuleWithoutMayVerifyMeansWhatItMeant(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		want bool
	}{
		{`{"prefix":"a","principal":"*","may_write":true}`, true},
		{`{"prefix":"a","principal":"*","may_write":false}`, false},
		{`{"prefix":"a","principal":"*","may_write":true,"may_verify":false}`, false},
		{`{"prefix":"a","principal":"*","may_write":true,"may_verify":true}`, true},
	} {
		var r AccessRule
		if err := json.Unmarshal([]byte(tc.doc), &r); err != nil {
			t.Fatal(err)
		}
		if r.MayVerify != tc.want {
			t.Errorf("%s: MayVerify = %v, want %v", tc.doc, r.MayVerify, tc.want)
		}
	}
}

// What a read answers says which it is, so the document sent back cannot
// be read as one from before the key existed.
func TestAnAccessRuleSpellsMayVerifyOut(t *testing.T) {
	out, err := json.Marshal(AccessRule{Prefix: "a", Principal: "*", MayWrite: true})
	if err != nil {
		t.Fatal(err)
	}
	var back AccessRule
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back.MayVerify {
		t.Errorf("an editor came back an approver: %s", out)
	}
}

func TestAccessRuleLevelsAreCumulative(t *testing.T) {
	got, err := ValidateAccessRules([]AccessRule{
		{Prefix: "a", Principal: "*", MayVerify: true},
		{Prefix: "b", Principal: "*", MayAdmin: true},
		{Prefix: "c", Principal: "*", MayWrite: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got[0].MayWrite {
		t.Error("may_verify does not imply may_write")
	}
	if !got[1].MayVerify || !got[1].MayWrite {
		t.Error("may_admin does not imply may_verify and may_write")
	}
	if got[2].MayVerify {
		t.Error("may_write implies may_verify")
	}
}

// The version of a policy that says what it said before the upgrade does
// not move, and narrowing an approver to an editor does move it.
func TestAccessPolicyVersionSeparatesEditorsFromApprovers(t *testing.T) {
	version := func(r AccessRule) string { return AccessPolicyVersion([]AccessRule{r}) }
	approver := version(AccessRule{Prefix: "a", Principal: "*", MayWrite: true, MayVerify: true})
	// sha256("a\x00*\x00rw\n"), what the same grant hashed to when
	// writing was verifying.
	if want := "166a0454397291f8721ab6101b64982af8a9b07a04d1e4e9d823a2dd3e6399fd"; approver != want {
		t.Errorf("an approver's version = %s, want %s", approver, want)
	}
	if approver == version(AccessRule{Prefix: "a", Principal: "*", MayWrite: true}) {
		t.Error("an editor and an approver share a version")
	}
}
