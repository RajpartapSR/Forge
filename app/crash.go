package app

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Crash reports. When something goes wrong inside Forge that it can recover from, a short report is written to the
// crashes folder in Forge's data folder, on this computer. Nothing is ever sent anywhere: Forge makes no network
// connection. The reports are read in Help > Crash Reports, explained in plain words, and the person decides whether
// to save one or to write to the author about it.
//
// A report holds the time, the screen, the kind of problem and a short reference. It holds no model data, no file
// names and no source code.

const (
	crashToken    = "CRASHTEST44332211" // typed into the search box of the Crash Reports page: makes a test report
	maxCrashFiles = 200
	crashFlagName = "running.flag"
)

// CrashEntry is one recorded problem.
type CrashEntry struct {
	ID      string    // the file name without its extension
	At      time.Time // when it happened, to the nanosecond
	Kind    string    // frame, work, exit or manual
	Screen  string    // the screen it happened on
	Err     string    // the short error text (paths removed)
	Ref     string    // a short code that groups identical problems
	Repeats int       // how many times in a row it happened
	Test    bool      // made on purpose
	Version string
}

type crashState struct {
	mu      sync.Mutex
	scr     string // the screen, for reports made from any goroutine
	lastRef string
	lastE   CrashEntry // the report that repeats are counted on
	unsaved bool       // lastE has a count that is not on disk yet
	lastAt  time.Time
	lastID  string
	lastW   time.Time // when the last report was written
	toast   time.Time // when the "recovered" message was last shown
	pending bool      // a message about a new crash is waiting for the UI
	dirty   bool      // the list on disk has changed

	// the Crash Reports page
	list   []CrashEntry
	loaded bool
	sel    string
	q      string
	fire   time.Time // the test crash was asked for: the message shows until it happens
	beat   time.Time
}

func (a *App) crashDir() string { return filepath.Join(a.dataDir, "crashes") }

var pathRe = regexp.MustCompile(`(?i)([a-z]:\\[^\s"':<>|*?]+|\\\\[^\s"':<>|*?]+|/(?:home|users|tmp|root)/[^\s"':<>|*?]+)`)

// cleanErr makes the text of a panic safe to keep: one short line, with file locations taken out.
func cleanErr(r interface{}) string {
	s := ""
	switch v := r.(type) {
	case error:
		s = v.Error()
	case string:
		s = v
	default:
		s = fmt.Sprint(v)
	}
	s = pathRe.ReplaceAllString(s, "<path>")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

// crashRef is a short code made from where the problem happened, so the same problem gets the same code.
func crashRef() string {
	pc := make([]uintptr, 24)
	n := runtime.Callers(3, pc)
	frames := runtime.CallersFrames(pc[:n])
	h := fnv.New32a()
	used := 0
	for {
		f, more := frames.Next()
		if strings.HasPrefix(f.Function, "forge/") && !strings.Contains(f.Function, "RecordCrash") {
			h.Write([]byte(f.Function))
			used++
		}
		if !more || used >= 3 {
			break
		}
	}
	return fmt.Sprintf("FRG-%08X", h.Sum32())
}

func crashText(e CrashEntry) string {
	lines := []string{
		"forge-crash=1",
		"time=" + e.At.Format(time.RFC3339Nano),
		"kind=" + e.Kind,
		"screen=" + e.Screen,
		"version=" + e.Version,
		"ref=" + e.Ref,
		"repeats=" + strconv.Itoa(maxInt(e.Repeats, 1)),
		"test=" + map[bool]string{true: "1", false: "0"}[e.Test],
		"error=" + e.Err,
	}
	return strings.Join(lines, "\n") + "\n"
}

func parseCrash(id string, b []byte) (CrashEntry, bool) {
	e := CrashEntry{ID: id, Repeats: 1}
	ok := false
	for _, ln := range strings.Split(string(b), "\n") {
		k, v, found := strings.Cut(strings.TrimRight(ln, "\r"), "=")
		if !found {
			continue
		}
		switch k {
		case "forge-crash":
			ok = true
		case "time":
			if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
				e.At = t
			}
		case "kind":
			e.Kind = v
		case "screen":
			e.Screen = v
		case "version":
			e.Version = v
		case "ref":
			e.Ref = v
		case "repeats":
			e.Repeats, _ = strconv.Atoi(v)
		case "test":
			e.Test = v == "1"
		case "error":
			e.Err = v
		}
	}
	if !ok || e.At.IsZero() {
		return e, false
	}
	if e.Repeats < 1 {
		e.Repeats = 1
	}
	return e, true
}

// writeCrash stores a report. The caller holds the lock.
func (a *App) writeCrash(e CrashEntry) (id string) {
	if a.dataDir == "" {
		return ""
	}
	dir := a.crashDir()
	os.MkdirAll(dir, 0o755)
	id = fmt.Sprintf("crash-%019d", e.At.UnixNano())
	for i := 0; ; i++ { // two reports in the same nanosecond cannot share a file
		if _, err := os.Stat(filepath.Join(dir, id+".log")); err != nil {
			break
		}
		id = fmt.Sprintf("crash-%019d-%d", e.At.UnixNano(), i+1)
	}
	e.ID = id
	if os.WriteFile(filepath.Join(dir, id+".log"), []byte(crashText(e)), 0o644) != nil {
		return ""
	}
	// keep the folder small: the oldest reports go first
	if files, err := os.ReadDir(dir); err == nil {
		var names []string
		for _, f := range files {
			if strings.HasPrefix(f.Name(), "crash-") && strings.HasSuffix(f.Name(), ".log") {
				names = append(names, f.Name())
			}
		}
		if len(names) > maxCrashFiles {
			sort.Strings(names)
			for _, n := range names[:len(names)-maxCrashFiles] {
				os.Remove(filepath.Join(dir, n))
			}
		}
	}
	return id
}

// RecordCrash writes a report about a problem Forge has recovered from. r is what was recovered; kind is "frame" (while
// drawing or handling input), "work" (a file job) or "manual" (a test). It can be called from any goroutine and never
// fails loudly: a problem in the reporting itself is ignored.
func (a *App) RecordCrash(r interface{}, kind string) {
	defer func() { recover() }()
	c := &a.crash
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	e := CrashEntry{At: now, Kind: kind, Screen: c.scr, Err: cleanErr(r), Ref: crashRef(), Repeats: 1, Test: kind == "manual", Version: a.Version}
	c.dirty = true
	// the same problem again and again (a fault in every frame, say) is one report that counts its repeats
	key := e.Ref + "|" + e.Err
	if !e.Test && key == c.lastRef && c.lastID != "" && now.Sub(c.lastAt) < 5*time.Second {
		c.lastAt = now
		c.lastE.Repeats++
		c.unsaved = true
		if now.Sub(c.lastW) > time.Second {
			a.flushCrashLocked()
		}
		return
	}
	a.flushCrashLocked()
	id := a.writeCrash(e)
	if id == "" {
		return
	}
	e.ID = id
	c.lastRef, c.lastAt, c.lastID, c.lastW, c.lastE, c.unsaved = key, now, id, now, e, false
	if !e.Test && now.Sub(c.toast) > 10*time.Second {
		c.toast, c.pending = now, true
	}
	if a.Host != nil {
		a.Host.Wake()
	}
}

// flushCrashLocked writes the repeat count of the last report if it is not on disk yet. The caller holds the lock.
func (a *App) flushCrashLocked() {
	c := &a.crash
	if !c.unsaved || c.lastID == "" {
		return
	}
	c.unsaved = false
	c.lastW = time.Now()
	os.WriteFile(filepath.Join(a.crashDir(), c.lastID+".log"), []byte(crashText(c.lastE)), 0o644)
}

func (a *App) flushCrash() {
	a.crash.mu.Lock()
	a.flushCrashLocked()
	a.crash.mu.Unlock()
}

// CrashRecovered is what the window code calls when it has caught a panic.
func (a *App) CrashRecovered(r interface{}) { a.RecordCrash(r, "frame") }

// setCrashScreen tells the recorder which screen is open.
func (a *App) setCrashScreen() {
	a.crash.mu.Lock()
	a.crash.scr = a.ScreenName()
	a.crash.mu.Unlock()
}

// crashStart looks for the mark an earlier run left behind: Forge removes it when it closes the normal way, so one
// that is still there means the last run ended without it (a crash too deep to catch, a power cut, Task Manager).
func (a *App) crashStart() {
	if a.dataDir == "" {
		return
	}
	dir := a.crashDir()
	os.MkdirAll(dir, 0o755)
	flag := filepath.Join(dir, crashFlagName)
	if st, err := os.Stat(flag); err == nil {
		a.crash.mu.Lock()
		a.writeCrash(CrashEntry{At: st.ModTime(), Kind: "exit", Screen: "", Ref: "FRG-EXIT0000", Repeats: 1, Version: a.Version})
		a.crash.dirty = true
		a.crash.mu.Unlock()
	}
	os.WriteFile(flag, []byte(time.Now().Format(time.RFC3339Nano)), 0o644)
}

// crashEnd runs when Forge closes the normal way.
func (a *App) crashEnd() {
	a.flushCrash()
	if a.dataDir != "" {
		os.Remove(filepath.Join(a.crashDir(), crashFlagName))
	}
}

// crashBeat keeps the time of the mark fresh, so an unexpected end is dated to within a minute.
func (a *App) crashBeat(now time.Time) {
	if now.Sub(a.crash.beat) < time.Minute {
		return
	}
	a.crash.beat = now
	if a.dataDir != "" {
		os.WriteFile(filepath.Join(a.crashDir(), crashFlagName), []byte(time.Now().Format(time.RFC3339Nano)), 0o644)
	}
}

// loadCrashes reads the reports from disk, newest first.
func (a *App) loadCrashes() []CrashEntry {
	a.flushCrash()
	var out []CrashEntry
	files, err := os.ReadDir(a.crashDir())
	if err != nil {
		return nil
	}
	for _, f := range files {
		n := f.Name()
		if !strings.HasPrefix(n, "crash-") || !strings.HasSuffix(n, ".log") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(a.crashDir(), n))
		if err != nil {
			continue
		}
		if e, ok := parseCrash(strings.TrimSuffix(n, ".log"), b); ok {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// CrashReports lists the recorded reports, newest first (used by the preview tests).
func (a *App) CrashReports() []CrashEntry { return a.loadCrashes() }

func (a *App) deleteCrash(id string) {
	a.crash.mu.Lock()
	if a.crash.lastID == id {
		a.crash.lastID, a.crash.lastRef, a.crash.unsaved = "", "", false
	}
	a.crash.mu.Unlock()
	os.Remove(filepath.Join(a.crashDir(), id+".log"))
	a.crash.loaded = false
	if a.crash.sel == id {
		a.crash.sel = ""
	}
}

func (a *App) deleteAllCrashes() {
	for _, e := range a.loadCrashes() {
		os.Remove(filepath.Join(a.crashDir(), e.ID+".log"))
	}
	a.crash.loaded, a.crash.sel = false, ""
	a.crash.mu.Lock()
	a.crash.lastID, a.crash.lastRef, a.crash.unsaved = "", "", false
	a.crash.mu.Unlock()
}

// ---------------------------------------------------------------- the words

// crashWhen is a date and time down to the second.
func crashWhen(t time.Time) string { return t.Local().Format("2 Jan 2006, 15:04:05") }

func crashWhenLong(t time.Time) string {
	return t.Local().Format("Monday 2 January 2006, 15:04:05 (MST -07:00)")
}

func areaName(screen string) string {
	switch screen {
	case "home":
		return "Home"
	case "nodes":
		return "the Vertices editor"
	case "tris":
		return "the Faces editor"
	case "uv":
		return "the UV editor"
	case "paint":
		return "Paint"
	case "export":
		return "Export"
	case "manual":
		return "the Manual Book"
	case "changes":
		return "the Change Logs"
	case "about":
		return "About Us"
	case "privacy", "terms", "notices":
		return "the legal pages"
	case "crashes":
		return "Crash Reports"
	case "welcome":
		return "the Welcome pages"
	}
	return ""
}

// crashWords is a report told in plain English.
type crashWords struct {
	Title    string
	Happened string
	Work     string
	Next     string
}

// explainCrash tells what a report means, without any program code.
func explainCrash(e CrashEntry) crashWords {
	where := areaName(e.Screen)
	in := ""
	if where != "" {
		in = " You were in " + where + " at the time."
	}
	switch {
	case e.Kind == "manual":
		return crashWords{
			Title:    "Test crash",
			Happened: "This report was made on purpose to check that crash recording works. Forge stopped what it was doing for a moment, wrote this report and carried on." + in,
			Work:     "Nothing happened to your model or your files.",
			Next:     "Nothing. This is only a test, so there is nothing to fix.",
		}
	case e.Kind == "exit":
		return crashWords{
			Title:    "Forge closed unexpectedly",
			Happened: "The last time Forge was open, it did not close the normal way. That can happen when the computer loses power or restarts suddenly, when Forge is ended from Task Manager, or when Forge meets a problem too serious to write a report about at the time.",
			Work:     "Forge saves your model automatically as you work. Use Continue where you left off on Home to check.",
			Next:     "If this was not a power cut or something you did, and it keeps happening, please send this report.",
		}
	case e.Kind == "plugin":
		return crashWords{
			Title:    "A plugin stopped working",
			Happened: "A program plugin failed several times in a row (it did not answer in time, stopped with an error or sent something Forge could not use), so Forge switched it off." + in,
			Work:     "Your model should be unchanged: Forge only applies a plugin's answer when all of it is valid.",
			Next:     "You can turn the plugin on again on the Plugins page. If it keeps failing, look for a newer version from its author.",
		}
	case e.Kind == "work":
		return crashWords{
			Title:    "A file could not be processed",
			Happened: "Forge ran into a problem while it was reading, writing or preparing a file, so it stopped that job and carried on." + in,
			Work:     "Your model should be unchanged.",
			Next:     "Try the same thing again. If it keeps failing with the same file, the file may be damaged or unusual, and sending this report will help.",
		}
	}
	low := strings.ToLower(e.Err)
	w := crashWords{Title: "Forge recovered from a problem"}
	switch {
	case strings.Contains(low, "index out of range"), strings.Contains(low, "slice bounds"):
		w.Title = "Forge looked for something that was not there"
		w.Happened = "Forge went looking for a piece of your model, such as a vertex, a face or a list entry, that was not there at that moment. It usually means two things changed at the same time."
	case strings.Contains(low, "nil pointer"), strings.Contains(low, "nil map"), strings.Contains(low, "invalid memory address"):
		w.Title = "Forge used something that was not ready"
		w.Happened = "Forge tried to use something that had not been set up yet, so it could not carry on with that step."
	case strings.Contains(low, "divide by zero"), strings.Contains(low, "division"):
		w.Title = "A calculation went wrong"
		w.Happened = "Forge tried to divide by zero in some arithmetic, for example when something was scaled down to nothing."
	case strings.Contains(low, "out of memory"), strings.Contains(low, "makeslice"), strings.Contains(low, "len out of range"), strings.Contains(low, "cap out of range"):
		w.Title = "Forge ran short of room"
		w.Happened = "Forge was asked to hold more than it could, or something of an impossible size, so it stopped that step."
	case strings.Contains(low, "interface conversion"), strings.Contains(low, "type assertion"):
		w.Title = "Forge got something it did not expect"
		w.Happened = "Forge received a value of a kind it did not expect, and could not carry on with that step."
	default:
		w.Happened = "Forge ran into an unexpected problem and stopped the step it was working on."
	}
	w.Happened += in
	w.Work = "Forge kept running. Your model is saved automatically."
	w.Next = "Carry on as normal. If it happens again, note what you were doing and send this report."
	if e.Repeats > 1 {
		w.Happened += " It happened " + strconv.Itoa(e.Repeats) + " times in a row."
	}
	return w
}

const crashTestNote = "This report was created on purpose to test crash recording. There is nothing to fix, so please do not send it to the developer."

// crashReportText is the whole report as a text file, for saving.
func crashReportText(e CrashEntry) string {
	w := explainCrash(e)
	var b strings.Builder
	b.WriteString("Forge crash report\n==================\n\n")
	b.WriteString(w.Title + "\n")
	b.WriteString("Date and time: " + e.At.Format("2 Jan 2006, 15:04:05 MST (-07:00)") + "\n")
	b.WriteString("Forge version: " + e.Version + "\n")
	if a := areaName(e.Screen); a != "" {
		b.WriteString("Where: " + a + "\n")
	}
	b.WriteString("\n")
	if e.Test {
		b.WriteString("NOTE: " + crashTestNote + "\n\n")
	}
	b.WriteString("What happened\n" + w.Happened + "\n\n")
	b.WriteString("What it means for your work\n" + w.Work + "\n\n")
	b.WriteString("What you can do\n" + w.Next + "\n\n")
	b.WriteString("For the developer\n")
	b.WriteString("Reference: " + e.Ref + "\n")
	if e.Err != "" && e.Kind != "exit" {
		b.WriteString("Error note: " + e.Err + "\n")
	}
	if e.Repeats > 1 {
		b.WriteString("Repeated: " + strconv.Itoa(e.Repeats) + " times in a row\n")
	}
	b.WriteString("\nThis report was written on your computer.\n")
	return b.String()
}

// crashMailURL is a Gmail draft for the report. It is opened in the browser; nothing is sent until the person presses
// Send there.
func crashMailURL(e CrashEntry) string {
	w := explainCrash(e)
	body := "Hello,\n\nForge recorded this problem:\n\n" + w.Title + "\nWhen: " + e.At.Format("2 Jan 2006, 15:04:05 (-07:00)") +
		"\nForge version: " + e.Version + "\nReference: " + e.Ref
	if a := areaName(e.Screen); a != "" {
		body += "\nWhere: " + a
	}
	if e.Err != "" && e.Kind != "exit" {
		body += "\nError note: " + e.Err
	}
	body += "\n\nWhat I was doing:\n\n\n(The full report is saved as a text file; attach it here if you can.)\n"
	return "https://mail.google.com/mail/?view=cm&fs=1&to=" + urlEscape(contactEmail) + "&su=" + urlEscape("Forge crash report "+e.Ref) + "&body=" + urlEscape(body)
}

func urlEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9', ch == '-', ch == '_', ch == '.', ch == '~':
			b.WriteByte(ch)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[ch>>4])
			b.WriteByte(hex[ch&15])
		}
	}
	return b.String()
}

// The preview tests reach these.
func ExplainCrash(e CrashEntry) crashWords { return explainCrash(e) }
func CrashReportText(e CrashEntry) string  { return crashReportText(e) }

// RunWorkForTest runs a file job the way the program does (used by the preview tests).
func (a *App) RunWorkForTest(work func() func()) { a.runWork(work, func(done func()) {}) }
