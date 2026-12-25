package store

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestLoadCaptureLimits(t *testing.T) {
	s := bridgeFixture(t)
	ctx := t.Context()
	piece := strings.Repeat("a", 5<<20)
	for _, tc := range []struct {
		id                string
		request, response []byte
		tooLarge          bool
	}{
		{"exact", []byte("{}"), bytes.Repeat([]byte("b"), maxCaptureBlock), false},
		{"single", []byte("{}"), bytes.Repeat([]byte("b"), maxCaptureBlock+1), true},
		{"repeated", []byte("{\"messages\":[\"" + strings.Join([]string{piece, piece, piece}, "\",\"") + "\"]}"), bytes.Repeat([]byte("b"), 1<<20), true},
	} {
		var id int64
		if err := s.Pool.QueryRow(ctx, "INSERT INTO request_logs(request_id,user_id,model,status,protocol) VALUES($1,1,'m1','success','chat') RETURNING id", tc.id).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := s.SaveCapture(ctx, Capture{RequestID: tc.id, Request: tc.request, Response: tc.response}); err != nil {
			t.Fatal(err)
		}
		v, err := s.LoadCapture(ctx, id)
		if tc.tooLarge {
			if !errors.Is(err, ErrCaptureTooLarge) {
				t.Fatalf("%s: %v", tc.id, err)
			}
		} else if err != nil || !bytes.Equal(v.Response, tc.response) {
			t.Fatalf("%s: %v", tc.id, err)
		}
	}
}
