package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	workday       = 8 * time.Hour
	minimumBreak  = 30 * time.Minute
	exitTolerance = 10 * time.Minute
)

// Lunch assumed when there is only 1 punch
var (
	assumedLunchStart = hm(12, 0)
	assumedLunchEnd   = hm(12, 30)
)

type block struct {
	start, end time.Duration // time since 00:00
	open       bool          // true = no closing punch (still in progress)
}

func main() {
	var nowFlag string
	flag.StringVar(&nowFlag, "agora", "", tr("flag.now"))
	flag.StringVar(&nowFlag, "saida", "", tr("flag.exit"))
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, tr("usage"))
	}
	args := splitArgs(flag.CommandLine, os.Args[1:])
	reused := false
	if len(args) == 0 {
		saved, err := loadLastPunches()
		if err != nil {
			fmt.Fprintln(os.Stderr, tr("error.prefix", err))
			flag.Usage()
			os.Exit(1)
		}
		args = saved
		reused = true
	}

	punches, err := parsePunches(args)
	if err != nil {
		fail(err.Error())
	}

	now := currentTime()
	if nowFlag != "" {
		now, err = parseTime(nowFlag)
		if err != nil {
			fail(tr("error.invalid_now", err))
		}
	}

	last := punches[len(punches)-1]
	if now < last {
		fail(tr("error.last_punch_after_now", fmtTime(last), fmtTime(now)))
	}

	if !reused {
		if err := saveLastPunches(punches); err != nil {
			fmt.Fprintln(os.Stderr, tr("warning.save_failed", err))
		}
	}

	r := calculate(punches, now)

	var notices []string
	if reused {
		var times []string
		for _, p := range punches {
			times = append(times, fmtTime(p))
		}
		notices = append(notices, tr("notice.reused", strings.Join(times, " ")))
	}
	if r.assumedLunch {
		notices = append(notices, tr("notice.assumed_lunch", fmtTime(assumedLunchStart), fmtTime(assumedLunchEnd)))
	}
	if r.onBreak {
		notices = append(notices, tr("notice.on_break", fmtTime(last), fmtTime(now)))
	}
	if r.onLunch {
		notices = append(notices, tr("notice.lunch_end", fmtTime(r.lunchEnd), fmtDur(minimumBreak)))
	}

	// ---- Output ----
	if len(punches) > 1 {
		printLine(tr("label.worked_until", fmtTime(last)), fmtDur(r.workedUntilLast))
	}
	printLine(tr("label.worked_until_now"), fmtDur(r.workedUntilNow))

	var totalBreak time.Duration
	var details []string
	for _, b := range r.breaks {
		totalBreak += b.end - b.start
		details = append(details, fmtRange(b.start, b.end))
	}
	if len(r.breaks) > 0 {
		text := fmt.Sprintf("%s (%s)", fmtDur(totalBreak), strings.Join(details, ", "))
		if r.assumedLunch {
			text += tr("value.assumed")
		}
		if totalBreak < minimumBreak {
			text += tr("value.below_minimum", fmtDur(minimumBreak))
		}
		label := tr("label.break")
		if len(r.breaks) > 1 {
			label = tr("label.breaks")
		}
		printLine(label, text)
	} else {
		printLine(tr("label.break"), tr("value.no_break"))
	}

	printLine(tr("label.expected_exit"), fmtExit(r.exit))
	if remaining := r.exit - now; remaining >= 0 {
		printLine(tr("label.remaining"), tr("value.with_now", fmtDur(remaining), fmtTime(now)))
	} else {
		printLine(tr("label.overtime"), tr("value.with_now", fmtDur(-remaining), fmtTime(now)))
	}
	printLine(tr("label.balance", fmtTime(now)), fmtBalance(now-r.exit))

	for _, n := range notices {
		fmt.Println("* " + n)
	}
}

// ---- Last punches persistence ----

// lastRecord keeps the original JSON keys (and file name) so that files saved
// by previous versions remain readable.
type lastRecord struct {
	Date    string   `json:"data"` // YYYY-MM-DD
	Punches []string `json:"marcacoes"`
}

func lastRecordPath() (string, error) {
	dir, err := os.UserConfigDir() // ~/.config on Linux
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ponto", "ultimo.json"), nil
}

func today() string {
	return time.Now().Format("2006-01-02")
}

func saveLastPunches(punches []time.Duration) error {
	path, err := lastRecordPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	rec := lastRecord{Date: today()}
	for _, p := range punches {
		rec.Punches = append(rec.Punches, fmtTime(p))
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func loadLastPunches() ([]string, error) {
	path, err := lastRecordPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, errors.New(tr("error.no_saved_punches"))
	}
	if err != nil {
		return nil, err
	}
	var rec lastRecord
	if err := json.Unmarshal(data, &rec); err != nil || len(rec.Punches) == 0 {
		return nil, errors.New(tr("error.invalid_file", path))
	}
	if rec.Date != today() {
		d, _ := time.Parse("2006-01-02", rec.Date)
		return nil, errors.New(tr("error.outdated_punches", d.Format(tr("date.day_month"))))
	}
	return rec.Punches, nil
}

// splitArgs allows flags in any position: the flag package stops at the first
// non-flag argument, so we store that argument and keep reading the rest.
func splitArgs(fs *flag.FlagSet, args []string) []string {
	var times []string
	for {
		fs.Parse(args)
		args = fs.Args()
		if len(args) == 0 {
			return times
		}
		times = append(times, args[0])
		args = args[1:]
	}
}

// result gathers everything that is displayed, to make testing easier.
type result struct {
	workedUntilLast time.Duration // worked until the last punch
	workedUntilNow  time.Duration
	breaks          []block
	exit            time.Duration
	assumedLunch    bool          // only 1 punch, lunch not registered yet
	onBreak         bool          // even number of punches
	onLunch         bool          // exactly 2 punches: out for lunch
	lunchEnd        time.Duration // earliest return from lunch (only if onLunch)
}

// calculate applies the rules to the actual punches and the current time.
func calculate(punches []time.Duration, now time.Duration) result {
	last := punches[len(punches)-1]
	r := result{
		workedUntilLast: workedUntil(punches, last),
		workedUntilNow:  workedUntil(punches, now),
	}
	calc := append([]time.Duration{}, punches...) // punches used in the calculation
	switch {
	case len(punches) == 1 && punches[0] < assumedLunchStart:
		calc = []time.Duration{punches[0], assumedLunchStart, assumedLunchEnd}
		r.assumedLunch = true
	case len(punches)%2 == 0:
		calc = append(calc, now)
		r.onBreak = true
	}
	if len(punches) == 2 {
		r.onLunch = true
		r.lunchEnd = last + minimumBreak
	}
	work, breaks := buildBlocks(calc)
	r.breaks = breaks
	r.exit = calculateExit(work)
	return r
}

// buildBlocks splits the punches into work blocks (in→out) and breaks (out→in).
// With an odd number of punches, the last block is left open.
func buildBlocks(punches []time.Duration) (work, breaks []block) {
	for i := 0; i < len(punches); i += 2 {
		if i+1 < len(punches) {
			work = append(work, block{start: punches[i], end: punches[i+1]})
		} else {
			work = append(work, block{start: punches[i], open: true})
		}
	}
	for i := 1; i+1 < len(punches); i += 2 {
		breaks = append(breaks, block{start: punches[i], end: punches[i+1]})
	}
	return
}

func calculateExit(work []block) time.Duration {
	var total time.Duration
	for _, b := range work {
		if b.open {
			return b.start + (workday - total)
		}
		dur := b.end - b.start
		if total+dur >= workday {
			return b.start + (workday - total)
		}
		total += dur
	}
	// Should not happen (the calculation always has an open block)
	return work[len(work)-1].end
}

// workedUntil sums the time worked according to the actual punches up to t.
func workedUntil(punches []time.Duration, t time.Duration) time.Duration {
	var total time.Duration
	for i := 0; i < len(punches); i += 2 {
		start := punches[i]
		end := t
		if i+1 < len(punches) && punches[i+1] < t {
			end = punches[i+1]
		}
		if end > start {
			total += end - start
		}
	}
	return total
}

func parsePunches(args []string) ([]time.Duration, error) {
	var out []time.Duration
	for _, a := range args {
		for _, s := range strings.Fields(a) { // also accepts a quoted "07:44 12:43"
			p, err := parseTime(s)
			if err != nil {
				return nil, err
			}
			if len(out) > 0 && p <= out[len(out)-1] {
				return nil, errors.New(tr("error.out_of_order", fmtTime(p), fmtTime(out[len(out)-1])))
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func parseTime(s string) (time.Duration, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, errors.New(tr("error.invalid_time", s))
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 || len(parts[1]) != 2 {
		return 0, errors.New(tr("error.invalid_time", s))
	}
	return hm(h, m), nil
}

func currentTime() time.Duration {
	n := time.Now()
	return hm(n.Hour(), n.Minute())
}

func hm(h, m int) time.Duration {
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
}

func fmtTime(d time.Duration) string {
	min := int(d.Minutes())
	return fmt.Sprintf("%02d:%02d", min/60, min%60)
}

// fmtRange formats a time range: 12:00 - 12:30.
func fmtRange(start, end time.Duration) string {
	return fmtTime(start) + " - " + fmtTime(end)
}

// fmtExit formats the exit time with its tolerance range: 17:06 (16:56 - 17:16).
func fmtExit(d time.Duration) string {
	return fmt.Sprintf("%s (%s)", fmtTime(d), fmtRange(d-exitTolerance, d+exitTolerance))
}

func fmtDur(d time.Duration) string {
	min := int(d.Minutes())
	h, m := min/60, min%60
	switch {
	case h == 0:
		return fmt.Sprintf("%dmin", m)
	case m == 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dh%02d", h, m)
	}
}

// fmtBalance formats with a sign: +45min, -1h15, 0min.
func fmtBalance(d time.Duration) string {
	switch {
	case d > 0:
		return "+" + fmtDur(d)
	case d < 0:
		return "-" + fmtDur(-d)
	default:
		return fmtDur(0)
	}
}

func printLine(label, value string) {
	dots := 28 - len([]rune(label))
	if dots < 3 {
		dots = 3
	}
	fmt.Printf("%s %s %s\n", label, strings.Repeat(".", dots), value)
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, tr("error.prefix", msg))
	os.Exit(1)
}
