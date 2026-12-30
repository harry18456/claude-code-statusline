package usage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testIdentity = "00112233445566778899aabbccddeeff"

func testState() state {
	return state{
		Version:     stateVersion,
		NextAttempt: testNow.Add(3 * time.Minute).Unix(),
		FetchedAt:   testNow.Add(-2 * time.Minute).Unix(),
		stamp:       stamp{ModTime: 123456789012345678, Size: 42},
		Identity:    testIdentity,
		Limits: limits{
			FiveHour: &Window{10, testNow.Add(time.Hour).Unix()},
			SevenDay: &Window{20, 0},
			Scoped:   []ScopedLimit{{"fable", Window{30.5, 0}}},
			Spend:    &Spend{UsedPercentage: 40, UsedUSD: 200, LimitUSD: 500},
		},
	}
}

func testStore(t *testing.T) store {
	return store{path: filepath.Join(t.TempDir(), "cache", "usage-x.json"), rename: os.Rename}
}

func (s store) mustWriteRaw(t *testing.T, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStatePath(t *testing.T) {
	if statePath("c", `C:\Cfg`, "windows") != statePath("c", `c:\cFG`, "windows") {
		t.Error("Windows paths that differ only in case do not share a file")
	}
	if statePath("c", "/Cfg", "linux") == statePath("c", "/cfg", "linux") {
		t.Error("Linux paths that differ in case share a file")
	}
	if statePath("c", "/a", "windows") == statePath("c", "/b", "windows") {
		t.Error("different directories share a file")
	}
	base := filepath.Base(statePath("c", "/a", "linux"))
	hash := strings.TrimSuffix(strings.TrimPrefix(base, "usage-"), ".json")
	if !validIdentity(hash) || filepath.Dir(statePath("c", "/a", "linux")) != "c" {
		t.Errorf("unexpected state file name %q", base)
	}
}

func TestStateRoundTrip(t *testing.T) {
	st := testStore(t)
	want := testState()
	if err := st.write(want); err != nil {
		t.Fatal(err)
	}
	got, err := st.read(testNow)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("read() = %+v, %v; want %+v", got, err, want)
	}
	entries, _ := os.ReadDir(filepath.Dir(st.path))
	if len(entries) != 1 {
		t.Fatalf("%d files after a write, want only the state file", len(entries))
	}
}

func TestStateReadUnusableContent(t *testing.T) {
	good, err := json.Marshal(testState())
	if err != nil {
		t.Fatal(err)
	}
	padded := string(good) + strings.Repeat(" ", maxStateSize-len(good))
	tests := []struct {
		name    string
		content string
		empty   bool
	}{
		{"exactly 64 KiB is read", padded, false},
		{"over 64 KiB", padded + " ", true},
		{"zero bytes", "", true},
		{"truncated", string(good[:len(good)/2]), true},
		{"array", "[]", true},
		{"null", "null", true},
		{"known version, wrong field type", `{"version":1,"next_attempt_at":"x"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := testStore(t)
			st.mustWriteRaw(t, tt.content)
			got, err := st.read(testNow)
			if err != nil {
				t.Fatalf("read() error = %v", err)
			}
			if isEmpty := reflect.DeepEqual(got, state{Version: stateVersion}); isEmpty != tt.empty {
				t.Fatalf("read() = %+v, want empty: %v", got, tt.empty)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		got, err := testStore(t).read(testNow)
		if err != nil || !reflect.DeepEqual(got, state{Version: stateVersion}) {
			t.Fatalf("read() = %+v, %v; want an empty state", got, err)
		}
	})
	t.Run("other read errors are reported", func(t *testing.T) {
		st := store{path: t.TempDir()}
		if _, err := st.read(testNow); err == nil {
			t.Fatal("read() of a directory did not fail")
		}
	})
}

func TestStateReadUnknownVersion(t *testing.T) {
	next := testNow.Add(3 * time.Minute).Unix()
	for _, version := range []string{`2`, `"1"`, `null`, `{}`} {
		s := testState()
		data, _ := json.Marshal(s)
		content := strings.Replace(string(data), `"version":1`, `"version":`+version, 1)
		st := testStore(t)
		st.mustWriteRaw(t, content)
		got, err := st.read(testNow)
		want := state{Version: stateVersion, NextAttempt: next}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("version %s: read() = %+v, %v; want %+v", version, got, err, want)
		}
	}
	st := testStore(t)
	st.mustWriteRaw(t, `{"version":2,"next_attempt_at":"tomorrow"}`)
	if got, err := st.read(testNow); err != nil || got.NextAttempt != 0 {
		t.Errorf("odd next attempt: read() = %+v, %v; want 0", got, err)
	}
}

func TestStateReadCleansValues(t *testing.T) {
	s := testState()
	s.Identity = "not a fingerprint"
	s.Limits.FiveHour = &Window{-4, -9}
	s.Limits.Spend = &Spend{UsedPercentage: 900, UsedUSD: 200, LimitUSD: 1e300}
	s.Limits.Scoped = []ScopedLimit{
		{"\x1b[31mRed", Window{130, 0}}, {"7d", Window{1, 0}}, {"b", Window{1, 0}}, {"B", Window{2, 0}},
		{"c", Window{}}, {"d", Window{}}, {"e", Window{}},
	}
	st := testStore(t)
	if err := st.write(s); err != nil {
		t.Fatal(err)
	}
	got, err := st.read(testNow)
	if err != nil {
		t.Fatal(err)
	}
	want := limits{
		FiveHour: &Window{0, 0}, SevenDay: s.Limits.SevenDay, Spend: &Spend{UsedPercentage: 100},
		Scoped: []ScopedLimit{{"31mred", Window{100, 0}}, {"b", Window{2, 0}}, {"c", Window{}}, {"d", Window{}}},
	}
	if !reflect.DeepEqual(got.Limits, want) || got.Identity != "" {
		t.Fatalf("read() = %+v, want limits %+v and no identity", got, want)
	}
}

func TestStateReadDropsImplausibleTimes(t *testing.T) {
	tests := []struct {
		name             string
		next, fetched    time.Duration
		keepNext, keepLm bool
	}{
		{"next attempt at the bound", 65 * time.Minute, 0, true, true},
		{"next attempt beyond the bound", 65*time.Minute + time.Second, 0, false, true},
		{"fetched at the bound", 0, 5 * time.Minute, true, true},
		{"fetched beyond the bound", 0, 5*time.Minute + time.Second, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := testState()
			s.NextAttempt = testNow.Add(tt.next).Unix()
			s.FetchedAt = testNow.Add(tt.fetched).Unix()
			st := testStore(t)
			if err := st.write(s); err != nil {
				t.Fatal(err)
			}
			got, _ := st.read(testNow)
			if (got.NextAttempt != 0) != tt.keepNext {
				t.Errorf("NextAttempt = %d, keep %v", got.NextAttempt, tt.keepNext)
			}
			if (got.Limits.FiveHour != nil) != tt.keepLm || (got.FetchedAt != 0) != tt.keepLm {
				t.Errorf("limits %+v fetched %d, keep %v", got.Limits, got.FetchedAt, tt.keepLm)
			}
		})
	}
}

func TestStateWriteRetriesRename(t *testing.T) {
	for _, failures := range []int{0, 2, 3} {
		st := testStore(t)
		calls := 0
		st.rename = func(from, to string) error {
			calls++
			if calls <= failures {
				return errors.New("busy")
			}
			return os.Rename(from, to)
		}
		start := time.Now()
		err := st.write(testState())
		if (err != nil) != (failures == 3) {
			t.Errorf("%d failures: write() error = %v", failures, err)
		}
		// Tries without a pause would all hit the same short lock.
		if took, want := time.Since(start), time.Duration(min(failures, 2))*20*time.Millisecond; took < want {
			t.Errorf("%d failures: write() took %v, want at least %v", failures, took, want)
		}
		if want := min(failures+1, 3); calls != want {
			t.Errorf("%d failures: %d rename calls, want %d", failures, calls, want)
		}
		if entries, _ := os.ReadDir(filepath.Dir(st.path)); failures == 3 && len(entries) != 0 {
			t.Errorf("a failed write left %d files", len(entries))
		}
	}
}

func TestStateRemoveStaleTemps(t *testing.T) {
	st := testStore(t)
	st.mustWriteRaw(t, "{}")
	dir, base := filepath.Dir(st.path), filepath.Base(st.path)
	files := map[string]struct {
		age  time.Duration
		keep bool
	}{
		base:                   {48 * time.Hour, true},
		base + ".tmp-1":        {61 * time.Minute, false},
		base + ".tmp-2":        {59 * time.Minute, true},
		"usage-y.json.tmp-1":   {48 * time.Hour, true},
		"unrelated.json.tmp-1": {48 * time.Hour, true},
	}
	for name, f := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, testNow, testNow.Add(-f.age)); err != nil {
			t.Fatal(err)
		}
	}
	st.removeStaleTemps(testNow)
	for name, f := range files {
		_, err := os.Stat(filepath.Join(dir, name))
		if (err == nil) != f.keep {
			t.Errorf("%s: stat error = %v, keep %v", name, err, f.keep)
		}
	}
}

func TestStateMerge(t *testing.T) {
	newer := testState()
	newer.NextAttempt += 600
	newer.FetchedAt += 60
	newer.Limits = limits{SevenDay: &Window{99, 0}}

	t.Run("same account takes the later values", func(t *testing.T) {
		s := testState()
		s.merge(newer)
		if s.NextAttempt != newer.NextAttempt || s.FetchedAt != newer.FetchedAt || !reflect.DeepEqual(s.Limits, newer.Limits) {
			t.Fatalf("merge() = %+v", s)
		}
	})
	t.Run("older values are ignored", func(t *testing.T) {
		s := newer
		s.merge(testState())
		if !reflect.DeepEqual(s, newer) {
			t.Fatalf("merge() = %+v", s)
		}
	})
	for _, identity := range []string{"", strings.Repeat("f", 32)} {
		s, other := testState(), newer
		other.Identity = identity
		s.merge(other)
		if !reflect.DeepEqual(s, testState()) {
			t.Fatalf("merge() took values of identity %q", identity)
		}
	}
	t.Run("two unknown accounts do not match", func(t *testing.T) {
		s, other := testState(), newer
		s.Identity, other.Identity = "", ""
		s.merge(other)
		if s.FetchedAt == other.FetchedAt {
			t.Fatal("merge() took values of an unknown account")
		}
	})
}

func TestStateSnapshot(t *testing.T) {
	at := func(d time.Duration) int64 { return testNow.Add(d).Unix() }
	tests := []struct {
		name         string
		age          time.Duration
		empty, stale bool
	}{
		{"fresh", 0, false, false},
		{"15 minutes", 15 * time.Minute, false, false},
		{"over 15 minutes", 15*time.Minute + time.Second, false, true},
		{"24 hours", 24 * time.Hour, false, true},
		{"over 24 hours", 24*time.Hour + time.Second, true, false},
		{"5 minutes ahead", -5 * time.Minute, false, false},
		{"over 5 minutes ahead", -5*time.Minute - time.Second, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := testState()
			s.FetchedAt = at(-tt.age)
			got := s.snapshot(testNow)
			if got.Empty() != tt.empty || got.Stale != tt.stale {
				t.Fatalf("snapshot() = %+v, want empty %v stale %v", got, tt.empty, tt.stale)
			}
		})
	}
	t.Run("a passed reset drops only that item", func(t *testing.T) {
		s := testState()
		s.Limits.FiveHour.ResetsAt = at(0)
		s.Limits.Scoped = []ScopedLimit{{"a", Window{1, at(-1)}}, {"b", Window{2, at(time.Second)}}}
		want := Snapshot{SevenDay: s.Limits.SevenDay, Spend: s.Limits.Spend, Scoped: s.Limits.Scoped[1:]}
		if got := s.snapshot(testNow); !reflect.DeepEqual(got, want) {
			t.Fatalf("snapshot() = %+v, want %+v", got, want)
		}
	})
	t.Run("nothing left is the zero value", func(t *testing.T) {
		s := testState()
		s.FetchedAt = at(-time.Hour)
		s.Limits = limits{}
		if got := s.snapshot(testNow); !reflect.DeepEqual(got, Snapshot{}) {
			t.Fatalf("snapshot() = %+v, want the zero value", got)
		}
	})
}

func TestSnapshotEmpty(t *testing.T) {
	w := &Window{}
	for _, s := range []Snapshot{{FiveHour: w}, {SevenDay: w}, {Spend: &Spend{}}, {Scoped: []ScopedLimit{{}}}} {
		if s.Empty() {
			t.Errorf("%+v is reported as empty", s)
		}
	}
	if !(Snapshot{}).Empty() || !(Snapshot{Stale: true}).Empty() {
		t.Error("a snapshot without items is not reported as empty")
	}
}
