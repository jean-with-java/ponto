package main

import (
	"flag"
	"strings"
	"testing"
	"time"
)

func h(s string) time.Duration {
	d, err := parseTime(s)
	if err != nil {
		panic(err)
	}
	return d
}

func hs(ss ...string) []time.Duration {
	var out []time.Duration
	for _, s := range ss {
		out = append(out, h(s))
	}
	return out
}

func TestParseTime(t *testing.T) {
	valid := map[string]string{"07:44": "07:44", "7:44": "07:44", "00:00": "00:00", "23:59": "23:59"}
	for in, want := range valid {
		got, err := parseTime(in)
		if err != nil || fmtTime(got) != want {
			t.Errorf("parseTime(%q) = %s, %v; want %s", in, fmtTime(got), err, want)
		}
	}
	for _, in := range []string{"", "0744", "24:00", "12:60", "12:5", "ab:cd", "12:30:00"} {
		if _, err := parseTime(in); err == nil {
			t.Errorf("parseTime(%q) should fail", in)
		}
	}
}

func TestParsePunches(t *testing.T) {
	got, err := parsePunches([]string{"07:44", "12:43 13:19"})
	if err != nil || len(got) != 3 {
		t.Fatalf("want 3 punches, got %v, %v", got, err)
	}
	if _, err := parsePunches([]string{"07:44", "07:00"}); err == nil {
		t.Error("out-of-order punches should fail")
	}
	if _, err := parsePunches([]string{"07:44", "07:44"}); err == nil {
		t.Error("repeated punches should fail")
	}
}

func TestFmtDur(t *testing.T) {
	cases := map[time.Duration]string{
		0:                            "0min",
		36 * time.Minute:             "36min",
		8 * time.Hour:                "8h",
		4*time.Hour + 59*time.Minute: "4h59",
		1*time.Hour + 5*time.Minute:  "1h05",
	}
	for in, want := range cases {
		if got := fmtDur(in); got != want {
			t.Errorf("fmtDur(%v) = %s; want %s", in, got, want)
		}
	}
}

func TestFmtRange(t *testing.T) {
	if got, want := fmtRange(h("12:00"), h("12:30")), "12:00 - 12:30"; got != want {
		t.Errorf("fmtRange = %s; want %s", got, want)
	}
}

func TestFmtExit(t *testing.T) {
	if got, want := fmtExit(h("17:06")), "17:06 (16:56 - 17:16)"; got != want {
		t.Errorf("fmtExit = %s; want %s", got, want)
	}
}

func TestCalculate(t *testing.T) {
	cases := []struct {
		name                  string
		punches               []string
		now                   string
		exit                  string
		workedUntilNow        string
		totalBreak            string
		assumedLunch, onBreak bool
		lunchEnd              string // empty = not out for lunch
	}{
		{"example with 3 punches", []string{"07:44", "12:43", "13:19"}, "15:08", "16:20", "6h48", "36min", false, false, ""},
		{"1 punch assumes lunch", []string{"07:44"}, "10:00", "16:14", "2h16", "30min", true, false, ""},
		{"1 punch after 12:00 does not assume lunch", []string{"12:30"}, "13:00", "20:30", "30min", "0min", false, false, ""},
		{"on break assumes return now", []string{"07:44", "12:43"}, "13:00", "16:01", "4h59", "17min", false, true, "13:13"},
		{"2 punches inform the end of lunch", []string{"08:36", "12:10"}, "12:50", "17:16", "3h34", "40min", false, true, "12:40"},
		{"4 punches are not lunch", []string{"08:00", "12:00", "13:00", "15:00"}, "15:10", "17:10", "6h", "1h10", false, true, ""},
		{"5 punches sum the breaks", []string{"07:44", "10:00", "10:15", "12:00", "12:40"}, "16:00", "16:39", "7h21", "55min", false, false, ""},
		{"overtime", []string{"07:44", "12:43", "13:00"}, "17:00", "16:01", "8h59", "17min", false, false, ""},
		{"workday completed before the last exit", []string{"07:00", "15:30", "16:00"}, "16:10", "15:00", "8h40", "30min", false, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := calculate(hs(c.punches...), h(c.now))
			var total time.Duration
			for _, b := range r.breaks {
				total += b.end - b.start
			}
			if fmtTime(r.exit) != c.exit {
				t.Errorf("exit = %s; want %s", fmtTime(r.exit), c.exit)
			}
			if fmtDur(r.workedUntilNow) != c.workedUntilNow {
				t.Errorf("worked until now = %s; want %s", fmtDur(r.workedUntilNow), c.workedUntilNow)
			}
			if fmtDur(total) != c.totalBreak {
				t.Errorf("break = %s; want %s", fmtDur(total), c.totalBreak)
			}
			if r.assumedLunch != c.assumedLunch || r.onBreak != c.onBreak {
				t.Errorf("assumedLunch=%v onBreak=%v; want %v %v", r.assumedLunch, r.onBreak, c.assumedLunch, c.onBreak)
			}
			lunchEnd := ""
			if r.onLunch {
				lunchEnd = fmtTime(r.lunchEnd)
			}
			if lunchEnd != c.lunchEnd {
				t.Errorf("lunch end = %q; want %q", lunchEnd, c.lunchEnd)
			}
		})
	}
}

func TestPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	if _, err := loadLastPunches(); err == nil {
		t.Fatal("should fail without a saved file")
	}
	if err := saveLastPunches(hs("07:44", "12:43", "13:19")); err != nil {
		t.Fatal(err)
	}
	got, err := loadLastPunches()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0] != "07:44" || got[2] != "13:19" {
		t.Errorf("loaded punches = %v", got)
	}
}

func TestSplitArgs(t *testing.T) {
	cases := [][]string{
		{"-agora", "17:00", "09:39", "12:32", "13:08"},
		{"09:39", "12:32", "13:08", "-agora", "17:00"},
		{"09:39", "-saida", "17:00", "12:32", "13:08"},
		{"09:39", "12:32", "13:08", "-saida=17:00"},
	}
	for _, args := range cases {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		var now string
		fs.StringVar(&now, "agora", "", "")
		fs.StringVar(&now, "saida", "", "")
		got := splitArgs(fs, args)
		if strings.Join(got, " ") != "09:39 12:32 13:08" || now != "17:00" {
			t.Errorf("%v: times=%v now=%q", args, got, now)
		}
	}
}

func TestFmtBalance(t *testing.T) {
	cases := map[time.Duration]string{
		75 * time.Minute:  "+1h15",
		-75 * time.Minute: "-1h15",
		0:                 "0min",
	}
	for in, want := range cases {
		if got := fmtBalance(in); got != want {
			t.Errorf("fmtBalance(%v) = %s; want %s", in, got, want)
		}
	}
}
