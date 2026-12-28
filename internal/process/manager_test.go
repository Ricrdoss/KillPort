package process

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type fakeAdapter struct {
	live                          domain.ProcessInfo
	listeners                     []domain.RawListener
	lookupErr, listErr, signalErr error
	after                         func() (domain.ProcessInfo, error)
	calls                         []domain.TerminationMode
	scans                         int
}

func (f *fakeAdapter) ListListeners(context.Context) ([]domain.RawListener, error) {
	f.scans++
	return f.listeners, f.listErr
}
func (f *fakeAdapter) GetProcess(context.Context, domain.ProcessID) (domain.ProcessInfo, error) {
	if len(f.calls) > 0 {
		return f.after()
	}
	return f.live, f.lookupErr
}
func (*fakeAdapter) CheckMode(domain.TerminationMode) error { return nil }

func (f *fakeAdapter) Terminate(_ context.Context, p domain.ProcessInfo, m domain.TerminationMode) error {
	if p.PID != f.live.PID || !p.StartedAt.Equal(f.live.StartedAt) {
		panic("signal sent without matching live identity")
	}
	f.calls = append(f.calls, m)
	return f.signalErr
}

func fixture() (domain.Listener, *fakeAdapter) {
	id := domain.ProcessID(os.Getpid() + 1)
	p := domain.ProcessInfo{PID: id, Name: "test", Executable: "/bin/test", StartedAt: time.Unix(1000, 0), IsAccessible: true}
	e := domain.Endpoint{Address: "127.0.0.1", Family: domain.IPv4}
	l := domain.Listener{PID: id, Port: 3000, Protocol: domain.ProtocolTCP, Endpoints: []domain.Endpoint{e}, Process: p}
	f := &fakeAdapter{live: p, listeners: []domain.RawListener{{PID: id, Port: l.Port, Protocol: l.Protocol, Endpoint: e}}, after: func() (domain.ProcessInfo, error) { return domain.ProcessInfo{}, domain.ErrNotFound }}
	return l, f
}

func TestRefusedTargets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*domain.Listener, *fakeAdapter)
		want   error
	}{
		{"self", func(l *domain.Listener, _ *fakeAdapter) { l.PID = domain.ProcessID(os.Getpid()); l.Process.PID = l.PID }, domain.ErrUnsafe},
		{"zero", func(l *domain.Listener, _ *fakeAdapter) { l.PID = 0; l.Process.PID = 0 }, domain.ErrUnsafe},
		{"init", func(l *domain.Listener, _ *fakeAdapter) { l.PID = 1; l.Process.PID = 1 }, domain.ErrUnsafe},
		{"negative", func(l *domain.Listener, _ *fakeAdapter) { l.PID = -1; l.Process.PID = -1 }, domain.ErrUnsafe},
		{"system", func(_ *domain.Listener, f *fakeAdapter) { f.live.System = true }, domain.ErrUnsafe},
		{"forged", func(l *domain.Listener, _ *fakeAdapter) { l.Process.PID++ }, domain.ErrUnsafe},
		{"missing start", func(l *domain.Listener, _ *fakeAdapter) { l.Process.StartedAt = time.Time{} }, domain.ErrUnsafe},
		{"missing executable", func(l *domain.Listener, _ *fakeAdapter) { l.Process.Executable = "" }, domain.ErrUnsafe},
		{"missing live executable", func(_ *domain.Listener, f *fakeAdapter) { f.live.Executable = " " }, domain.ErrUnsafe},
		{"missing endpoints", func(l *domain.Listener, _ *fakeAdapter) { l.Endpoints = nil }, domain.ErrUnsafe},
		{"missing name", func(_ *domain.Listener, f *fakeAdapter) { f.live.Name = "<unknown>" }, domain.ErrUnsafe},
		{"stale PID", func(_ *domain.Listener, f *fakeAdapter) { f.live.StartedAt = f.live.StartedAt.Add(time.Nanosecond) }, domain.ErrChanged},
		{"exec", func(_ *domain.Listener, f *fakeAdapter) { f.live.Executable = "other" }, domain.ErrChanged},
		{"unverified", func(l *domain.Listener, _ *fakeAdapter) { l.Process.IsAccessible = false }, domain.ErrPermission},
		{"vanished", func(_ *domain.Listener, f *fakeAdapter) { f.lookupErr = domain.ErrNotFound }, domain.ErrNotFound},
		{"permission", func(_ *domain.Listener, f *fakeAdapter) { f.lookupErr = domain.ErrPermission }, domain.ErrPermission},
		{"partial", func(_ *domain.Listener, f *fakeAdapter) { f.listErr = domain.ErrPartial }, domain.ErrPartial},
		{"port", func(_ *domain.Listener, f *fakeAdapter) { f.listeners[0].Port++ }, domain.ErrChanged},
		{"owner", func(_ *domain.Listener, f *fakeAdapter) { f.listeners[0].PID++ }, domain.ErrChanged},
		{"endpoint", func(_ *domain.Listener, f *fakeAdapter) { f.listeners[0].Endpoint.Address = "::1" }, domain.ErrChanged},
		{"port bypass", func(l *domain.Listener, _ *fakeAdapter) { l.Port = 0 }, domain.ErrUnsafe},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, f := fixture()
			tc.change(&l, f)
			if err := New(f, time.Second).Stop(t.Context(), l, domain.Force); !errors.Is(err, tc.want) || len(f.calls) > 0 {
				t.Fatal(err, f.calls)
			}
		})
	}
}

func TestModeAndSignal(t *testing.T) {
	for _, tc := range []struct {
		mode    domain.TerminationMode
		failure error
	}{{domain.Graceful, nil}, {domain.Force, nil}, {domain.Graceful, domain.ErrUnsupported}, {domain.Force, domain.ErrPermission}, {domain.Force, domain.ErrTermination}} {
		l, f := fixture()
		f.signalErr = tc.failure
		err := New(f, time.Second).Stop(t.Context(), l, tc.mode)
		if !errors.Is(err, tc.failure) || len(f.calls) != 1 || f.calls[0] != tc.mode {
			t.Error(err, f.calls)
		}
	}
	l, f := fixture()
	if err := New(f, time.Second).Stop(t.Context(), l, "other"); !errors.Is(err, domain.ErrInvalid) || len(f.calls) > 0 {
		t.Error(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := New(f, time.Second).Stop(ctx, l, domain.Graceful); !errors.Is(err, context.Canceled) || len(f.calls) > 0 {
		t.Error(err)
	}
}

func TestWaitWithoutEscalation(t *testing.T) {
	l, f := fixture()
	f.after = func() (domain.ProcessInfo, error) { return f.live, nil }
	if err := New(f, 10*time.Millisecond).Stop(t.Context(), l, domain.Graceful); !errors.Is(err, domain.ErrTermination) || len(f.calls) != 1 {
		t.Error(err, f.calls)
	}
}

func TestPIDReusedAfterSignal(t *testing.T) {
	l, f := fixture()
	direct := domain.Listener{PID: l.PID, Process: l.Process}
	f.after = func() (domain.ProcessInfo, error) {
		replacement := f.live
		replacement.StartedAt = time.Now()
		return replacement, nil
	}
	if err := New(f, time.Second).Stop(t.Context(), direct, domain.Force); err != nil || len(f.calls) != 1 || f.scans != 0 {
		t.Error(err, f.calls, f.scans)
	}
}

func TestExitObservationErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want error
	}{
		{domain.ErrPermission, domain.ErrPermission},
		{nil, domain.ErrTermination},
	} {
		l, f := fixture()
		f.after = func() (domain.ProcessInfo, error) { return domain.ProcessInfo{}, tc.err }
		if err := New(f, time.Second).Stop(t.Context(), l, domain.Graceful); !errors.Is(err, tc.want) || len(f.calls) != 1 {
			t.Error(err, f.calls)
		}
	}
	l, f := fixture()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.after = func() (domain.ProcessInfo, error) {
		cancel()
		return f.live, nil
	}
	if err := New(f, time.Second).Stop(ctx, l, domain.Force); !errors.Is(err, context.Canceled) || len(f.calls) != 1 {
		t.Error(err, f.calls)
	}
}
