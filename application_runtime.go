package main

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"fyne.io/fyne/v2"

	"nmf/internal/config"
	"nmf/internal/configscript"
	"nmf/internal/fileinfo"
	"nmf/internal/jobs"
	"nmf/internal/keymanager"
	"nmf/internal/search"
	"nmf/internal/secret"
	customtheme "nmf/internal/theme"
	"nmf/internal/ui"
	"nmf/internal/watcher"
)

var errNoInteractiveWindow = errors.New("no open window is available for an interactive prompt")

// ApplicationRuntime owns services shared by every FileManager window.
type ApplicationRuntime struct {
	app                     fyne.App
	config                  *config.Config
	state                   *config.State
	stateManager            *config.StateManager
	customTheme             *customtheme.CustomTheme
	configScript            *configscript.Runtime
	watchHub                *watcher.WatchHub
	jobManager              *jobs.Manager
	jobsWindowController    *JobsWindowController
	idleMemory              *idleMemoryRelease
	promptBroker            *applicationPromptBroker
	windows                 *fileManagerWindowRegistry
	navigationHistoryEvents *navigationHistoryEventHub
	searchMatchers          *search.Provider
	viewerSearchText        string
	viewerSearchMatchCase   bool
	debugLogDir             string
	heapDumpRunning         bool // owned by the Fyne thread, shared across windows
	debugDumps              sync.WaitGroup
	closeOnce               sync.Once
}

type applicationRuntimeOptions struct {
	Config       *config.Config
	State        *config.State
	StateManager *config.StateManager
	CustomTheme  *customtheme.CustomTheme
	ConfigScript *configscript.Runtime
	DebugLogDir  string
}

func newApplicationRuntime(app fyne.App, options applicationRuntimeOptions) *ApplicationRuntime {
	broker := newApplicationPromptBroker()
	newSearchProvider := search.NewProvider
	if options.Config.UI.Search.RomajiTable == "azik" {
		newSearchProvider = search.NewAZIKProvider
	}
	runtime := &ApplicationRuntime{
		app:                     app,
		config:                  options.Config,
		state:                   options.State,
		stateManager:            options.StateManager,
		customTheme:             options.CustomTheme,
		configScript:            options.ConfigScript,
		debugLogDir:             options.DebugLogDir,
		watchHub:                watcher.NewWatchHub(debugPrint),
		jobManager:              jobs.GetManager(),
		jobsWindowController:    NewJobsWindowController(app, debugPrint),
		promptBroker:            broker,
		windows:                 newFileManagerWindowRegistry(),
		navigationHistoryEvents: newNavigationHistoryEventHub(),
		searchMatchers:          newSearchProvider(debugPrint),
	}
	runtime.idleMemory = newIdleMemoryRelease(runtime.jobManager)
	lifecycle := app.Lifecycle()
	lifecycle.SetOnEnteredForeground(func() {
		runtime.idleMemory.setBackground(false)
		bringFileManagerWindowsToFront(runtime)
	})
	lifecycle.SetOnExitedForeground(func() {
		deactivateFileManagerWindows(runtime)
		runtime.idleMemory.setBackground(true)
	})

	// These package-level hooks bridge VFS code to the one application-scoped
	// cache and broker. New windows register prompt targets with the broker;
	// they never replace the hooks themselves.
	fileinfo.SetCredentialsProvider(fileinfo.NewCachedCredentialsProvider(broker))
	fileinfo.SetArchivePasswordProvider(fileinfo.NewCachedArchivePasswordProvider(broker))
	fileinfo.SetSecretStore(nil)
	if store, err := secret.NewKeyringStore(); err == nil {
		fileinfo.SetSecretStore(store)
	}

	return runtime
}

// Close releases the application-scoped resources that need releasing. The
// other two the runtime owns deliberately do not appear here: WatchHub sources
// shut themselves down when their last subscriber unsubscribes, which every
// window does on close, and the jobs manager is a process-lifetime singleton
// (jobs.GetManager). Neither has, or wants, a shutdown entry point.
func (r *ApplicationRuntime) Close() {
	if r == nil {
		return
	}
	r.closeOnce.Do(func() {
		if r.idleMemory != nil {
			r.idleMemory.close()
		}
		if r.jobsWindowController != nil {
			r.jobsWindowController.Close()
		}
	})
}

func (r *ApplicationRuntime) registerWindowPrompts(fm *FileManager) {
	if r == nil || r.promptBroker == nil || fm == nil {
		return
	}
	target := applicationPromptTarget{
		smb:      ui.NewSMBCredentialsProvider(fm.window, fm.keyManager, fm.config.UI.KeyBindings),
		archive:  ui.NewArchivePasswordProvider(fm.window, fm.keyManager, fm.config.UI.KeyBindings),
		conflict: newWindowConflictResolver(fm.window, fm.keyManager, fm.config.UI.KeyBindings),
	}
	fm.promptTargetID, fm.promptUnregister = r.promptBroker.Register(target)
	r.promptBroker.SetActive(fm.promptTargetID, true)
}

func newWindowConflictResolver(window fyne.Window, km *keymanager.KeyManager, bindings []config.KeyBindingEntry) jobs.ConflictResolver {
	return func(ctx context.Context, req jobs.ConflictRequest) jobs.ConflictResolution {
		if ctx == nil {
			ctx = context.Background()
		}
		done := make(chan jobs.ConflictResolution, 1)
		dlg := ui.NewConflictDialog(req, km, bindings)
		fyne.Do(func() {
			if ctx.Err() != nil {
				return
			}
			dlg.ShowDialog(window, func(res jobs.ConflictResolution) {
				done <- res
			})
		})

		select {
		case <-ctx.Done():
			fyne.Do(dlg.CancelJob)
			return jobs.ConflictResolution{Action: jobs.ConflictCancelJob}
		case res := <-done:
			return res
		}
	}
}

type applicationPromptTarget struct {
	smb      fileinfo.CredentialsProvider
	archive  fileinfo.ArchivePasswordProvider
	conflict jobs.ConflictResolver
}

type registeredPromptTarget struct {
	applicationPromptTarget
	ctx    context.Context
	cancel context.CancelFunc
}

// applicationPromptBroker serializes interactive prompts and selects their
// window at request time. Jobs retain this broker, not a FileManager window.
type applicationPromptBroker struct {
	mu       sync.Mutex
	targets  map[uint64]registeredPromptTarget
	order    []uint64
	nextID   uint64
	activeID uint64
	prompt   chan struct{}
}

func newApplicationPromptBroker() *applicationPromptBroker {
	return &applicationPromptBroker{
		targets: make(map[uint64]registeredPromptTarget),
		prompt:  make(chan struct{}, 1),
	}
}

func (b *applicationPromptBroker) Register(target applicationPromptTarget) (uint64, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.targets[id] = registeredPromptTarget{applicationPromptTarget: target, ctx: ctx, cancel: cancel}
	b.order = append(b.order, id)
	b.mu.Unlock()

	var once sync.Once
	return id, func() {
		once.Do(func() {
			b.unregister(id)
		})
	}
}

func (b *applicationPromptBroker) unregister(id uint64) {
	b.mu.Lock()
	target, ok := b.targets[id]
	delete(b.targets, id)
	if b.activeID == id {
		b.activeID = 0
	}
	for i, candidate := range b.order {
		if candidate == id {
			b.order = append(b.order[:i], b.order[i+1:]...)
			break
		}
	}
	b.mu.Unlock()
	if ok {
		target.cancel()
	}
}

func (b *applicationPromptBroker) SetActive(id uint64, active bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if active {
		if _, ok := b.targets[id]; ok {
			b.activeID = id
		}
		return
	}
	if b.activeID == id {
		b.activeID = 0
	}
}

func (b *applicationPromptBroker) target() (registeredPromptTarget, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if target, ok := b.targets[b.activeID]; ok {
		return target, true
	}
	for i := len(b.order) - 1; i >= 0; i-- {
		if target, ok := b.targets[b.order[i]]; ok {
			return target, true
		}
	}
	return registeredPromptTarget{}, false
}

func (b *applicationPromptBroker) acquire(ctx context.Context) bool {
	select {
	case b.prompt <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (b *applicationPromptBroker) release() {
	<-b.prompt
}

func (b *applicationPromptBroker) Get(ctx context.Context, host, share, relPath string) (fileinfo.Credentials, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !b.acquire(ctx) {
		return fileinfo.Credentials{}, ctx.Err()
	}
	defer b.release()
	target, ok := b.target()
	if !ok || target.smb == nil {
		return fileinfo.Credentials{}, errNoInteractiveWindow
	}
	promptCtx, cancel := promptTargetContext(ctx, target.ctx)
	defer cancel()
	return target.smb.Get(promptCtx, host, share, relPath)
}

func (b *applicationPromptBroker) GetArchivePassword(ctx context.Context, req fileinfo.ArchivePasswordRequest) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !b.acquire(ctx) {
		return "", ctx.Err()
	}
	defer b.release()
	target, ok := b.target()
	if !ok || target.archive == nil {
		return "", fmt.Errorf("%w: %w", fileinfo.ErrArchivePasswordRequired, errNoInteractiveWindow)
	}
	promptCtx, cancel := promptTargetContext(ctx, target.ctx)
	defer cancel()
	return target.archive.GetArchivePassword(promptCtx, req)
}

func (b *applicationPromptBroker) ResolveConflict(ctx context.Context, req jobs.ConflictRequest) jobs.ConflictResolution {
	if ctx == nil {
		ctx = context.Background()
	}
	if !b.acquire(ctx) {
		return jobs.ConflictResolution{Action: jobs.ConflictCancelJob}
	}
	defer b.release()
	target, ok := b.target()
	if !ok || target.conflict == nil {
		return jobs.ConflictResolution{Action: jobs.ConflictCancelJob}
	}
	promptCtx, cancel := promptTargetContext(ctx, target.ctx)
	defer cancel()
	return target.conflict(promptCtx, req)
}

func promptTargetContext(requestCtx, targetCtx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(requestCtx)
	stop := context.AfterFunc(targetCtx, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}
