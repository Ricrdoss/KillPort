package discovery

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func TestGrouping(t *testing.T) {
	records := []domain.RawListener{raw(9, "::1"), raw(9, "0:0:0:0:0:0:0:1"), raw(9, "0.0.0.0"), raw(2, "::"), raw(0, "127.0.0.1"), raw(9, "::")}
	records[5].Port = 80
	rows, err := List(t.Context(), snapshot{records: records})
	if err != nil || len(rows) != 4 || rows[0].Port != 80 || rows[1].PID != 0 || len(rows[1].Process.Warnings) == 0 || rows[2].PID != 2 {
		t.Fatal(rows, err)
	}
	if got := rows[3].Endpoints; len(got) != 2 || got[0].Address != "0.0.0.0" || got[1].Address != "::1" {
		t.Fatal(got)
	}
	slices.Reverse(records)
	again, err := List(t.Context(), snapshot{records: records})
	if err != nil || !reflect.DeepEqual(rows, again) {
		t.Fatal(again, err)
	}
}

func TestPartialAndFailure(t *testing.T) {
	for _, tc := range []struct {
		s     snapshot
		count int
		want  error
	}{
		{snapshot{[]domain.RawListener{raw(8, "::1")}, domain.ErrPartial}, 1, domain.ErrPartial},
		{snapshot{[]domain.RawListener{raw(8, "bad"), raw(9, "::1")}, nil}, 1, domain.ErrPartial},
		{snapshot{[]domain.RawListener{raw(8, "::1")}, domain.ErrPermission}, 0, domain.ErrPermission},
	} {
		rows, err := List(t.Context(), tc.s)
		if !errors.Is(err, tc.want) || len(rows) != tc.count {
			t.Error(rows, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := List(ctx, snapshot{}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}
