package ui

import "testing"

func TestHistory(t *testing.T) {
	// Each step applies an operation and then checks where we are.
	type step struct {
		op      string // "push", "back", "fwd"
		url     string // for push
		wantOK  bool   // for back/fwd
		wantCur string
		wantLen int
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{
			name: "back and forward",
			steps: []step{
				{op: "push", url: "a", wantCur: "a", wantLen: 1},
				{op: "push", url: "b", wantCur: "b", wantLen: 2},
				{op: "back", wantOK: true, wantCur: "a", wantLen: 2},
				{op: "back", wantOK: false, wantCur: "a", wantLen: 2},
				{op: "fwd", wantOK: true, wantCur: "b", wantLen: 2},
				{op: "fwd", wantOK: false, wantCur: "b", wantLen: 2},
			},
		},
		{
			name: "push after back truncates forward entries",
			steps: []step{
				{op: "push", url: "a", wantCur: "a", wantLen: 1},
				{op: "push", url: "b", wantCur: "b", wantLen: 2},
				{op: "push", url: "c", wantCur: "c", wantLen: 3},
				{op: "back", wantOK: true, wantCur: "b", wantLen: 3},
				{op: "back", wantOK: true, wantCur: "a", wantLen: 3},
				{op: "push", url: "d", wantCur: "d", wantLen: 2},
				{op: "fwd", wantOK: false, wantCur: "d", wantLen: 2},
			},
		},
		{
			name: "pushing the current URL is a no-op",
			steps: []step{
				{op: "push", url: "a", wantCur: "a", wantLen: 1},
				{op: "push", url: "a", wantCur: "a", wantLen: 1},
			},
		},
		{
			name: "empty history cannot move",
			steps: []step{
				{op: "back", wantOK: false, wantLen: 0},
				{op: "fwd", wantOK: false, wantLen: 0},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var h History
			for i, s := range tt.steps {
				switch s.op {
				case "push":
					h.Push(s.url)
				case "back":
					if ok := h.Move(-1); ok != s.wantOK {
						t.Fatalf("step %d: back ok = %v, want %v", i, ok, s.wantOK)
					}
				case "fwd":
					if ok := h.Move(1); ok != s.wantOK {
						t.Fatalf("step %d: fwd ok = %v, want %v", i, ok, s.wantOK)
					}
				}
				cur, _ := h.Current()
				if cur.URL != s.wantCur {
					t.Fatalf("step %d: current = %q, want %q", i, cur.URL, s.wantCur)
				}
				if h.Len() != s.wantLen {
					t.Fatalf("step %d: len = %d, want %d", i, h.Len(), s.wantLen)
				}
			}
		})
	}
}

func TestHistoryOffsetsSurviveMoves(t *testing.T) {
	var h History
	h.Push("a")
	h.SetOffset(42)
	h.Push("b")
	h.Move(-1)
	if cur, _ := h.Current(); cur.Offset != 42 {
		t.Errorf("offset = %d, want 42", cur.Offset)
	}
	h.SetURL("a2")
	if u, _ := h.Peek(0); u != "a2" {
		t.Errorf("SetURL: got %q", u)
	}
}
