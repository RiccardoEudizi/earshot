package views

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"earshot/internal/capture"
	"earshot/internal/export"
	"earshot/internal/models"
	"earshot/internal/pipeline"
	"earshot/internal/prefs"
	"earshot/internal/proofread"
	"earshot/internal/session"
	"earshot/internal/speech"
	"earshot/internal/store"

	"github.com/egoist/mygo"
	mygoaudio "github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// Engine status values.
const (
	StatusMissing     = "missing"
	StatusDownloading = "downloading"
	StatusLoading     = "loading"
	StatusReady       = "ready"
	StatusError       = "error"
)

// App is the window's state. Its View is the function MyGo builds frames
// from, on the main thread.
type App struct {
	Win  *mygo.Window
	Dark bool

	p     palette
	theme *ui.Theme

	Sessions []*session.Session
	Active   string
	Query    string

	// On-device models.
	Demo         bool
	ModelsDir    string
	Downloader   *models.Downloader
	Engine       *speech.Engine
	EngineStatus string
	EngineErr    string
	Downloading  bool
	DLDone       int64
	DLTotal      int64
	DLFile       string
	cancelDL     context.CancelFunc

	// Recording.
	Recording     bool
	Refining      bool
	Started       time.Time
	Elapsed       time.Duration
	Levels        []float32
	levelMu       sync.Mutex
	sysLevels     []float32
	micLevels     []float32
	Recorder      *pipeline.Recorder
	Store         *store.Store
	Status        string
	Notice        string
	Transcribing  bool
	ProofRead     *proofread.Manager
	Proofreading  bool
	ProofDone     int
	ProofTotal    int
	ProofErr      string
	proofCancel   context.CancelFunc
	PDDownloading bool
	PDDone        int64
	PDTotal       int64
	PDErr         string
	pdCancel      context.CancelFunc
	pdAutoRun     bool // start the active session once this download ends
	ShowProofread bool

	// Playback.
	Playing   bool
	Position  time.Duration
	stopPlay  chan struct{}
	player    *mygoaudio.Player
	audioFile *os.File
	playGen   int
	stopTick  chan struct{}

	ShowSettings bool
	ShowSetup    bool
	ShowExport   bool
	ShowSpeakers bool
	ShowLanguage bool
	ExportFormat int
	PrefsPath    string
	Follow       bool

	Source      int    // 0 both, 1 system, 2 microphone
	Diarize     bool   // refine speakers after a recording
	MaxSpeakers string // "Auto" or a count
	ThemeMode   int    // 0 system, 1 dark, 2 light
	Proofread   bool   // proofread transcripts with LFM2.5
	Language    string // default language for new sessions

	autoStarted bool
	quitting    bool

	themeSource mygo.ThemeSource

	transcriptState ui.ListState
	sessionsState   ui.ListState
	proofList       ui.ListState
}

// New returns the app in its initial state.
func New() *App {
	a := &App{
		Dark:         true,
		p:            darkPalette(),
		Follow:       true,
		Diarize:      true,
		ThemeMode:    0,
		MaxSpeakers:  "Auto",
		Language:     "auto",
		EngineStatus: StatusMissing,
		Status:       "idle",
	}
	switch os.Getenv("EARSHOT_THEME") {
	case "light":
		a.ThemeMode = 2
	case "dark":
		a.ThemeMode = 1
	case "system":
		a.ThemeMode = 0
	}
	if os.Getenv("EARSHOT_DEMO") != "" {
		a.Demo = true
		a.ThemeMode = 1
		a.Levels = demoLevels(120)
		a.EngineStatus = StatusReady
		a.Sessions = demoSessions()
		if len(a.Sessions) > 0 {
			a.Active = a.Sessions[0].ID
			a.Position = 12 * time.Second
		}
	}
	return a
}

// Start wires the app to its window and to the files on disk. Call it once
// the window exists.
func (a *App) Start(win *mygo.Window) {
	a.Win = win
	if a.Demo {
		return
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		a.EngineStatus = StatusError
		a.EngineErr = err.Error()
		return
	}
	a.PrefsPath = filepath.Join(dir, "prefs.json")
	resDir, _ := mygo.App.Path(mygo.PathResources)
	if resDir == "" {
		resDir = "resources"
	}
	backendDir := resDir
	if exe, err := os.Executable(); err == nil {
		// The Windows package puts llama.dll and the CPU backends beside the
		// executable, where the loader finds them at startup too.
		backendDir = filepath.Dir(exe)
	}
	a.ProofRead = proofread.New(filepath.Join(dir, "models", "proofread"), backendDir)
	p := prefs.Load(a.PrefsPath)
	a.Source = p.Source
	a.Diarize = p.Diarize
	a.MaxSpeakers = p.MaxSpeakers
	a.ThemeMode = p.ThemeMode
	a.Language = p.Language
	a.Proofread = p.Proofread
	a.ModelsDir = filepath.Join(dir, "models")
	if p := os.Getenv("EARSHOT_MODELS"); p != "" {
		a.ModelsDir = p
	}
	a.Downloader = models.New(a.ModelsDir)
	switch os.Getenv("EARSHOT_SOURCE") {
	case "system":
		a.Source = 1
	case "mic":
		a.Source = 2
	}

	if a.Store, err = store.New(filepath.Join(dir, "sessions")); err != nil {
		a.EngineErr = err.Error()
	} else if list, err := a.Store.List(); err == nil {
		a.Sessions = list
		for _, s := range a.Sessions {
			if proofread.Sanitize(s) > 0 {
				a.saveSession(s)
			}
		}
		if len(a.Sessions) > 0 {
			a.Active = a.Sessions[0].ID
		}
	}
	switch os.Getenv("EARSHOT_SHOW") {
	case "export":
		a.ShowExport = true
	case "speakers":
		a.ShowSpeakers = true
	case "settings":
		a.ShowSettings = true
	case "setup":
		a.ShowSetup = true
	}
	if os.Getenv("EARSHOT_SKIP_ENGINE") != "" {
		a.EngineStatus = StatusReady
		if os.Getenv("EARSHOT_AUTOPROOF") != "" && a.ProofRead != nil && a.ProofRead.Ready() && a.Active != "" {
			a.Proofread = true
			win.Update(func() { a.startProofread(a.Active) })
		}
		win.Invalidate()
		return
	}
	if a.Downloader.Ready() {
		a.loadEngine()
	} else {
		a.EngineStatus = StatusMissing
	}
	win.Invalidate()
}

func (a *App) loadEngine() {
	a.EngineStatus = StatusLoading
	a.EngineErr = ""
	threads := runtime.NumCPU()/2 - 1
	if threads < 2 {
		threads = 2
	}
	if threads > 6 {
		threads = 6
	}
	if v := os.Getenv("EARSHOT_THREADS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			threads = n
		}
	}
	provider := os.Getenv("EARSHOT_PROVIDER")
	if provider == "" {
		provider = "cpu"
	}
	go func() {
		eng, err := speech.NewWith(models.Resolve(a.ModelsDir), threads, provider)
		if a.Win == nil {
			return
		}
		a.Win.Update(func() {
			if err != nil {
				a.EngineStatus = StatusError
				a.EngineErr = err.Error()
				return
			}
			eng.Warmup()
			a.Engine = eng
			a.EngineStatus = StatusReady
			a.Status = "ready"
			a.ShowSetup = false
			if env := os.Getenv("EARSHOT_AUTORECORD"); env != "" && !a.autoStarted {
				a.autoStarted = true
				a.startRecording()
				if d, err := time.ParseDuration(env); err == nil && a.Win != nil {
					time.AfterFunc(d, func() { a.Win.Update(a.stopRecording) })
				}
			}
		})
	}()
}

// HandleQuit keeps the window open while a recording finishes, then quits.
func (a *App) HandleQuit(win *mygo.Window) {
	handle := func(prevent func()) {
		if a.ProofRead != nil {
			a.ProofRead.Stop()
		}
		if a.Recording && !a.quitting {
			prevent()
			a.quitting = true
			a.stopRecording()
		}
	}
	win.OnClose(func(e *mygo.CloseEvent) { handle(e.PreventDefault) })
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { handle(e.PreventDefault) })
}

// StartDownload fetches the models, then loads them.
func (a *App) StartDownload() {
	if a.Downloading || a.Downloader == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelDL = cancel
	a.Downloading = true
	a.EngineStatus = StatusDownloading
	a.EngineErr = ""
	go func() {
		err := a.Downloader.Ensure(ctx, func(file string, done, total int64) {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() {
				a.DLFile = file
				a.DLDone = done
				a.DLTotal = total
			})
		})
		if a.Win == nil {
			return
		}
		a.Win.Update(func() {
			a.Downloading = false
			a.cancelDL = nil
			if err != nil {
				a.EngineStatus = StatusError
				a.EngineErr = err.Error()
				return
			}
			a.loadEngine()
		})
	}()
}

func (a *App) CancelDownload() {
	if a.cancelDL != nil {
		a.cancelDL()
	}
}

func (a *App) active() *session.Session {
	return a.find(a.Active)
}

func (a *App) find(id string) *session.Session {
	for _, s := range a.Sessions {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// SyncTheme follows the desktop's light or dark appearance.
func (a *App) SyncTheme() {
	if a.Win == nil {
		return
	}
	dark := mygo.Theme.IsDark()
	if dark != a.Dark || a.theme == nil || a.theme.Dark != dark {
		a.Win.Update(func() { a.Dark = dark })
	}
	mygo.Theme.OnUpdated(func() {
		a.Win.Update(func() { a.Dark = mygo.Theme.IsDark() })
	})
}

// View builds the window.
func (a *App) View(c *ui.Context) {
	src := mygo.ThemeSystem
	switch a.ThemeMode {
	case 1:
		src = mygo.ThemeDark
	case 2:
		src = mygo.ThemeLight
	}
	if mygo.App.IsReady() && a.themeSource != src {
		a.themeSource = src
		mygo.Theme.SetSource(src)
	}
	dark := a.Dark
	switch a.ThemeMode {
	case 1:
		dark = true
	case 2:
		dark = false
	default:
		dark = mygo.Theme.IsDark()
	}
	a.Dark = dark
	if a.theme == nil || a.theme.Dark != a.Dark {
		if a.Dark {
			a.p = darkPalette()
		} else {
			a.p = lightPalette()
		}
		a.theme = themeFor(a.Dark)
		c.SetTheme(a.theme)
	}
	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	} else {
		c.Root().Background(a.p.bg)
	}
	if a.ShowSettings {
		a.settingsView(c)
		return
	}
	if a.enginePage() {
		a.onboarding(c)
		return
	}
	bar := c.TitleBar()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c, bar)
		ui.Box(c).Width(1).Background(a.p.border)
		a.content(c, bar)
	})
	a.exportDialog(c)
	a.speakersDialog(c)
	a.languageDialog(c)
	a.proofreadDialog(c)
}

// enginePage reports whether the window should show the model page
// instead of a session.
func (a *App) enginePage() bool {
	if a.Demo {
		return false
	}
	if a.EngineStatus == StatusReady {
		a.ShowSetup = false
		return false
	}
	// With sessions already on disk, keep them browsable and show the
	// model state in the record button and the footer instead.
	return a.ShowSetup || len(a.Sessions) == 0
}

// startRecording creates a session and begins listening.
func (a *App) startRecording() {
	if a.Recording || a.Refining || a.Proofreading {
		return
	}
	if a.Engine == nil || a.EngineStatus != StatusReady {
		a.ShowSetup = true
		return
	}
	now := time.Now()
	id := fmt.Sprintf("%d", now.UnixMilli())
	dir := ""
	if a.Store != nil {
		var err error
		dir, err = a.Store.Create(id)
		if err != nil {
			a.Notice = "Cannot create the session: " + err.Error()
			return
		}
	} else {
		dir = os.TempDir()
	}
	s := &session.Session{
		ID:       id,
		Title:    "Recording · " + now.Format("Jan 2, 15:04"),
		Started:  now,
		Language: a.Language,
		Audio:    filepath.Join(dir, "mix.wav"),
	}
	a.Sessions = append([]*session.Session{s}, a.Sessions...)
	a.Active = s.ID
	a.Recording = true
	a.Refining = false
	a.Started = now
	a.Elapsed = 0
	a.Playing = false
	a.levelMu.Lock()
	a.sysLevels = make([]float32, 110)
	a.micLevels = make([]float32, 110)
	a.levelMu.Unlock()
	a.transcriptState.FollowEnd = true

	opts := pipeline.Options{
		Dir:         dir,
		Engine:      a.Engine,
		VADModel:    models.Resolve(a.ModelsDir).VAD,
		System:      a.Source != 2,
		Mic:         a.Source != 1 && os.Getenv("EARSHOT_SYSTEM_FILE") == "",
		SystemFile:  os.Getenv("EARSHOT_SYSTEM_FILE"),
		MaxSpeakers: a.maxSpeakers(),
		Threshold:   speech.DiarThresholdFor(),
		Refine:      a.Diarize,
	}
	hooks := pipeline.Hooks{
		OnSegment: func(seg session.Segment, sp session.Speaker) {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() { a.addSegment(id, seg, sp) })
		},
		OnLevel: func(kind capture.Kind, level float32) {
			a.pushLevel(kind, level)
		},
		OnStatus: func(s string) {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() { a.Status = s })
		},
		OnBusy: func(busy bool) {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() { a.Transcribing = busy })
		},
		OnRefined: func(segs []session.Segment, speakers []session.Speaker) {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() {
				if sess := a.find(id); sess != nil {
					sess.Segments = segs
					sess.Speakers = speakers
				}
			})
		},
		OnDone: func() {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() { a.finishRecording(id) })
		},
	}
	rec, err := pipeline.Start(opts, hooks)
	if err != nil {
		a.Recording = false
		a.Notice = "Cannot listen: " + err.Error()
		a.Sessions = a.Sessions[1:]
		a.Active = ""
		return
	}
	a.Recorder = rec
	a.stopTick = make(chan struct{})
	go a.clock(a.stopTick)
}

func (a *App) maxSpeakers() int {
	if a.MaxSpeakers == "" || a.MaxSpeakers == "Auto" {
		return 0
	}
	var n int
	fmt.Sscanf(a.MaxSpeakers, "%d", &n)
	return n
}

func (a *App) addSegment(id string, seg session.Segment, sp session.Speaker) {
	s := a.find(id)
	if s == nil {
		return
	}
	known := false
	for _, existing := range s.Speakers {
		if existing.ID == sp.ID {
			known = true
			break
		}
	}
	if !known {
		s.Speakers = append(s.Speakers, sp)
	}
	// Rows arrive from the system and microphone pumps, so keep them in
	// time order.
	at := sort.Search(len(s.Segments), func(i int) bool { return s.Segments[i].Start > seg.Start })
	s.Segments = append(s.Segments, session.Segment{})
	copy(s.Segments[at+1:], s.Segments[at:])
	s.Segments[at] = seg
	if seg.End > s.Duration {
		s.Duration = seg.End
	}
}

// levelSnapshot returns the bars to draw, combining the sources the
// session is recording.
func (a *App) levelSnapshot() []float32 {
	if a.Demo {
		return a.Levels
	}
	a.levelMu.Lock()
	defer a.levelMu.Unlock()
	switch a.Source {
	case 1:
		return append([]float32(nil), a.sysLevels...)
	case 2:
		return append([]float32(nil), a.micLevels...)
	default:
		out := make([]float32, len(a.sysLevels))
		for i := range out {
			out[i] = a.sysLevels[i]
			if i < len(a.micLevels) && a.micLevels[i] > out[i] {
				out[i] = a.micLevels[i]
			}
		}
		return out
	}
}

// pushLevel records a meter value from the capture goroutine and asks for
// a frame without rebuilding the whole view.
func (a *App) pushLevel(kind capture.Kind, level float32) {
	v := float32(math.Sqrt(float64(level)))
	if v > 1 {
		v = 1
	}
	a.levelMu.Lock()
	if a.sysLevels == nil {
		a.sysLevels = make([]float32, 110)
		a.micLevels = make([]float32, 110)
	}
	ring := a.sysLevels
	if kind == capture.Mic {
		ring = a.micLevels
	}
	copy(ring, ring[1:])
	ring[len(ring)-1] = v
	a.levelMu.Unlock()
	// The live waveform already asks for frames through AnimationFrameRate;
	// invalidating the whole window for every 20 ms audio block was making
	// dragging and the meter stutter.
}

// stopRecording ends the clock and starts the offline pass.
func (a *App) stopRecording() {
	if !a.Recording {
		return
	}
	a.Recording = false
	a.Transcribing = false
	if !a.Started.IsZero() {
		a.Elapsed = time.Since(a.Started)
	}
	if a.stopTick != nil {
		close(a.stopTick)
		a.stopTick = nil
	}
	s := a.active()
	if s != nil {
		if s.Duration < a.Elapsed {
			s.Duration = a.Elapsed
		}
		if strings.HasPrefix(s.Title, "Recording · ") {
			s.Title = "Session · " + s.Started.Format("Jan 2, 15:04")
		}
		// Keep the live transcript even if the app closes during the
		// refinement pass.
		a.saveSession(s)
	}
	if a.Recorder != nil {
		a.Recorder.Stop()
	}
	a.Refining = a.Diarize
	a.Status = "refining"
}

func (a *App) finishRecording(id string) {
	a.Refining = false
	a.Transcribing = false
	a.Recorder = nil
	a.Status = "ready"
	if os.Getenv("EARSHOT_AUTOPLAY") != "" {
		a.togglePlay()
	}
	s := a.find(id)
	if s == nil {
		return
	}
	if s.Duration == 0 && a.Elapsed > 0 {
		s.Duration = a.Elapsed
	}
	if strings.HasPrefix(s.Title, "Recording · ") {
		s.Title = "Session · " + s.Started.Format("Jan 2, 15:04")
	}
	a.saveSession(s)
	if a.Proofread && !a.quitting && a.ProofRead != nil && a.ProofRead.Ready() && len(s.Segments) > 0 {
		a.startProofread(id)
	}
	if a.quitting {
		a.closePlayer()
		mygo.App.Quit()
	}
}

// startRefine re-runs the offline speaker pass on a finished session, so a
// recording made without diarization, or an older one, can be relabeled.
func (a *App) startRefine(id string) {
	if a.Refining || a.Recording || a.Proofreading {
		return
	}
	if a.Engine == nil || a.EngineStatus != StatusReady {
		a.Notice = "Load the models before refining speakers."
		return
	}
	s := a.find(id)
	if s == nil || len(s.Segments) == 0 {
		a.Notice = "Nothing to refine."
		return
	}
	dir := ""
	if a.Store != nil {
		dir = a.Store.Dir(id)
	} else if s.Audio != "" {
		dir = filepath.Dir(s.Audio)
	}
	if dir == "" {
		a.Notice = "This session has no audio to refine."
		return
	}
	maxSpeakers := a.maxSpeakers()
	segs := append([]session.Segment(nil), s.Segments...)
	prev := append([]session.Speaker(nil), s.Speakers...)
	a.Refining = true
	a.Status = "refining"
	a.Notice = ""
	go func() {
		out, speakers, err := pipeline.Refine(dir, a.Engine, maxSpeakers, speech.DiarThresholdFor(), segs, prev)
		if a.Win == nil {
			return
		}
		a.Win.Update(func() {
			a.Refining = false
			a.Status = "ready"
			if err != nil {
				a.Notice = "Speaker refinement failed: " + err.Error()
				return
			}
			if sess := a.find(id); sess != nil {
				sess.Segments = out
				sess.Speakers = speakers
				a.saveSession(sess)
			}
			a.Notice = "Speaker labels refined."
		})
	}()
}

func (a *App) clock(done chan struct{}) {
	// The display only needs whole seconds; rebuilding the view five times a
	// second competed with dragging and painting.
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	start := time.Now()
	for {
		select {
		case <-done:
			return
		case <-tk.C:
			if a.Win == nil {
				continue
			}
			el := time.Since(start)
			a.Win.Update(func() { a.Elapsed = el })
		}
	}
}

func (a *App) ToggleRecord() { a.toggleRecord() }
func (a *App) OpenSettings() { a.ShowSettings = true }
func (a *App) OpenExport()   { a.ShowExport = true }
func (a *App) OpenSpeakers() { a.ShowSpeakers = true }

func (a *App) toggleRecord() {
	if a.Recording {
		a.stopRecording()
		return
	}
	a.startRecording()
}

func (a *App) togglePlay() {
	if a.player != nil {
		if a.Playing {
			a.player.Pause()
			a.Playing = false
			a.playGen++
			if a.stopPlay != nil {
				close(a.stopPlay)
				a.stopPlay = nil
			}
			return
		}
		a.player.Play()
		a.Playing = true
		a.runPlayTicker()
		return
	}
	s := a.active()
	if s == nil || s.Audio == "" {
		a.Notice = "This session has no audio on disk."
		return
	}
	f, err := os.Open(s.Audio)
	if err != nil {
		a.Notice = "Cannot open the recording: " + err.Error()
		return
	}
	p, err := mygoaudio.OpenStream(f)
	if err != nil {
		f.Close()
		a.Notice = "Cannot play the recording: " + err.Error()
		return
	}
	p.SetPreservesPitch(true).SetVolume(0.9)
	p.OnEnd(func() {
		if a.Win != nil {
			a.Win.Update(func() {
				a.Playing = false
				a.Position = 0
			})
		}
	})
	a.player = p
	a.audioFile = f
	a.Position = 0
	a.Playing = true
	p.Play()
	a.runPlayTicker()
}

func (a *App) runPlayTicker() {
	a.playGen++
	gen := a.playGen
	done := make(chan struct{})
	a.stopPlay = done
	go func() {
		tk := time.NewTicker(180 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-done:
				return
			case <-tk.C:
				if a.Win == nil {
					continue
				}
				a.Win.Update(func() {
					if gen != a.playGen || a.player == nil {
						return
					}
					if !a.player.Playing() {
						a.Playing = false
						a.stopPlay = nil
						return
					}
					a.Position = a.player.Position()
				})
			}
		}
	}()
}

func (a *App) closePlayer() {
	if a.stopPlay != nil {
		close(a.stopPlay)
		a.stopPlay = nil
	}
	a.playGen++
	if a.player != nil {
		a.player.Stop()
		a.player.Close()
		a.player = nil
	}
	if a.audioFile != nil {
		a.audioFile.Close()
		a.audioFile = nil
	}
	a.Playing = false
	a.Position = 0
}

func (a *App) selectSession(id string) {
	a.closePlayer()
	a.Active = id
	a.Follow = true
	a.Notice = ""
}

// SaveExport asks where to write the transcript and writes it.
func (a *App) SaveExport() {
	s := a.active()
	if s == nil {
		return
	}
	f := export.Format(a.ExportFormat)
	if f < 0 || int(f) >= len(export.Formats) {
		f = export.Markdown
	}
	data := export.Render(s, f)
	name := slug(s.Title) + "." + f.Ext()
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.Win,
			Title:       "Export transcript",
			DefaultPath: name,
			Filters:     []mygo.FileFilter{{Name: f.Name(), Extensions: []string{f.Ext()}}},
		})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			a.Win.Update(func() { a.Notice = "Export failed: " + err.Error() })
			return
		}
		a.Win.Update(func() { a.Notice = "Exported " + filepath.Base(path) })
	}()
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	last := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			last = false
		case !last:
			b.WriteByte('-')
			last = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "session"
	}
	return out
}

// StartProofreadDownload fetches the optional LFM2.5 model.
func (a *App) StartProofreadDownload() {
	if a.PDDownloading || a.ProofRead == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.pdCancel = cancel
	a.PDDownloading = true
	a.PDErr = ""
	go func() {
		err := a.ProofRead.EnsureModel(ctx, func(_ string, done, total int64) {
			if a.Win == nil {
				return
			}
			a.Win.Update(func() { a.PDDone, a.PDTotal = done, total })
		})
		if a.Win == nil {
			return
		}
		a.Win.Update(func() {
			a.PDDownloading = false
			a.pdCancel = nil
			auto := a.pdAutoRun
			a.pdAutoRun = false
			if err != nil {
				a.PDErr = err.Error()
				a.Notice = "LFM2.5 download failed."
				return
			}
			a.Notice = "LFM2.5 is ready."
			if auto && a.Active != "" {
				a.ShowSettings = false
				a.startProofread(a.Active)
			}
		})
	}()
}

// CancelProofreading stops the current pass; corrections already applied
// stay.
func (a *App) CancelProofreading() {
	if a.proofCancel != nil {
		a.proofCancel()
		a.Notice = "Proofreading canceled."
	}
}

func (a *App) CancelProofreadDownload() {
	if a.pdCancel != nil {
		a.pdCancel()
	}
}

// proofreadCount counts the rows that proofreading changed.
func (a *App) proofreadCount(s *session.Session) int {
	n := 0
	for _, seg := range s.Segments {
		if seg.Corrected {
			n++
		}
	}
	return n
}

// startProofread reviews the finished rows with LFM2.5. It runs in the
// background and applies corrections as they come.
func (a *App) startProofread(id string) {
	if a.Proofreading || a.Recording || a.Refining || a.ProofRead == nil {
		return
	}
	if !a.ProofRead.Ready() {
		a.Notice = "Download LFM2.5 in Settings to proofread."
		a.ShowSettings = true
		return
	}
	s := a.find(id)
	if s == nil || len(s.Segments) == 0 {
		return
	}
	type job struct {
		index int
		text  string
	}
	jobs := make([]job, 0, len(s.Segments))
	for i, seg := range s.Segments {
		text := seg.Text
		if seg.Original != "" {
			text = seg.Original
		}
		if len(strings.Fields(text)) < 2 {
			continue
		}
		jobs = append(jobs, job{i, text})
	}
	if len(jobs) == 0 {
		a.Notice = "Nothing to proofread."
		return
	}
	lang := s.Language
	ctx, cancel := context.WithCancel(context.Background())
	a.proofCancel = cancel
	a.Proofreading = true
	a.ProofDone = 0
	a.ProofTotal = len(jobs)
	a.ProofErr = ""
	changed := 0
	go func() {
		defer func() {
			if a.Win != nil {
				a.Win.Update(func() {
					a.Proofreading = false
					a.ProofDone = a.ProofTotal
					if os.Getenv("EARSHOT_SHOW") == "proofread" {
						a.ShowProofread = true
					}
					if a.ProofErr == "" {
						if changed > 0 {
							a.Notice = fmt.Sprintf("Proofread %d rows, %d changed.", a.ProofTotal, changed)
						} else {
							a.Notice = "Proofreading found nothing to change."
						}
					}
					a.saveSession(a.find(id))
				})
			}
		}()
		for n, j := range jobs {
			if ctx.Err() != nil {
				return
			}
			res, err := a.ProofRead.Correct(ctx, j.text, lang)
			if err != nil {
				if a.Win != nil {
					a.Win.Update(func() { a.ProofErr = err.Error() })
				}
				return
			}
			if res.Changed() {
				changed++
			}
			if a.Win != nil {
				a.Win.Update(func() {
					sess := a.find(id)
					if sess == nil || j.index >= len(sess.Segments) {
						return
					}
					seg := &sess.Segments[j.index]
					if res.Changed() {
						if seg.Original == "" {
							seg.Original = j.text
						}
						seg.Text = res.Corrected
						seg.Corrected = true
					} else if seg.Original != "" {
						seg.Text = seg.Original
						seg.Corrected = false
					}
					a.ProofDone = n + 1
				})
			}
			if n%3 == 2 {
				if a.Win != nil {
					a.Win.Update(func() { a.saveSession(a.find(id)) })
				}
			}
		}
	}()
}

// revertAllProofreading puts every row back as it was recognized.
func (a *App) revertAllProofreading(s *session.Session) {
	if s == nil {
		return
	}
	for i := range s.Segments {
		if s.Segments[i].Corrected {
			s.Segments[i].Text = s.Segments[i].Original
			s.Segments[i].Corrected = false
		}
	}
	a.saveSession(s)
}

// revertOneProofreading puts one row back.
func (a *App) revertOneProofreading(s *session.Session, i int) {
	if s == nil || i < 0 || i >= len(s.Segments) {
		return
	}
	seg := &s.Segments[i]
	if seg.Corrected {
		seg.Text = seg.Original
		seg.Corrected = false
		a.saveSession(s)
	}
}

// savePrefs remembers the settings that apply to the next launch.
func (a *App) savePrefs() {
	if a.PrefsPath == "" {
		return
	}
	_ = prefs.Save(a.PrefsPath, prefs.Prefs{
		Source:      a.Source,
		Diarize:     a.Diarize,
		MaxSpeakers: a.MaxSpeakers,
		ThemeMode:   a.ThemeMode,
		Language:    a.Language,
		Proofread:   a.Proofread,
	})
}

func (a *App) saveSession(s *session.Session) {
	if a.Store != nil && s != nil {
		_ = a.Store.Save(s)
	}
}

func (a *App) deleteSession(id string) {
	if a.Recording && a.Active == id {
		a.Notice = "Stop the recording before deleting it."
		return
	}
	a.closePlayer()
	if a.Store != nil {
		if err := a.Store.Delete(id); err != nil {
			a.Notice = "Cannot delete: " + err.Error()
			return
		}
	}
	for i, s := range a.Sessions {
		if s.ID == id {
			a.Sessions = append(a.Sessions[:i], a.Sessions[i+1:]...)
			break
		}
	}
	if a.Active == id {
		a.Active = ""
		if len(a.Sessions) > 0 {
			a.Active = a.Sessions[0].ID
		}
	}
	a.Notice = "Session deleted"
}

func (a *App) filtered() []*session.Session {
	q := strings.ToLower(strings.TrimSpace(a.Query))
	if q == "" {
		return a.Sessions
	}
	out := make([]*session.Session, 0, len(a.Sessions))
	for _, s := range a.Sessions {
		if strings.Contains(strings.ToLower(s.Title), q) {
			out = append(out, s)
			continue
		}
		for _, seg := range s.Segments {
			if strings.Contains(strings.ToLower(seg.Text), q) {
				out = append(out, s)
				break
			}
		}
	}
	return out
}

func (a *App) speakerColor(s session.Speaker) ui.Color {
	if s.ID == "you" {
		return a.p.speakers[4]
	}
	return a.p.speakers[s.Color%len(a.p.speakers)]
}

func demoLevels(n int) []float32 {
	out := make([]float32, n)
	for i := range out {
		x := float64(i)
		v := 0.10 + 0.42*math.Abs(math.Sin(x*0.31))*math.Abs(math.Sin(x*0.071+0.8)) + 0.08*math.Abs(math.Sin(x*1.9))
		if i > n-40 {
			v *= float64(n-i) / 40
		}
		out[i] = float32(v)
	}
	return out
}
