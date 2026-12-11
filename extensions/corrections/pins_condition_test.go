package corrections

import "testing"

func TestReverseProjectNeedsExplicitOriginalCondition(t *testing.T) {
	for _, tc := range []struct {
		q, c string
		want bool
	}{
		{"What is the onsite reimbursement deadline?", "reimbursement deadline", true},
		{"What is the onsite reimbursement form?", "reimbursement deadline", false},
		{"days?", "day", false}, {"a deadliner is available", "deadline", false},
		{"请问报销时限是多久", "报销时限", true},
		{"请问报销时限", "时限", false},
	} {
		if got := originalNamesCondition(tc.q, tc.c); got != tc.want {
			t.Fatalf("%q / %q = %v", tc.q, tc.c, got)
		}
	}
}
