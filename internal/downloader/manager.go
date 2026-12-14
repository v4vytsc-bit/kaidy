package downloader

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Status describes the lifecycle state of a download job.
type Status string

const (
	StatusQueued      Status = "Queued"
	StatusResolving   Status = "Resolving"
	StatusDownloading Status = "Downloading"
	StatusPaused      Status = "Paused"
	StatusDone        Status = "Completed"
	StatusFailed      Status = "Failed"
	StatusCancelled   Status = "Cancelled"
)

// JobRequest describes an episode queued for download.
type JobRequest struct {
	AnimeTitle    string
	ProviderID    string
	ProviderName  string
	MalID         int
	AnilistID     int
	EpisodeNumber int
	EpisodeLabel  string
	Mode          string // "sub" or "dub"
	Quality       string // "1080p", "720p", "480p", "360p", "best", "worst"
}

// ResolvedStream contains the stream URL and playback/download hints from a provider.
type ResolvedStream struct {
	URL          string
	Referrer     string
	SubtitleURL  string
	UserAgent    string
	ProviderName string
}

// ResolveFunc resolves a JobRequest into a downloadable stream URL + headers.
type ResolveFunc func(ctx context.Context, req JobRequest) (ResolvedStream, error)

// JobSnapshot is an immutable view of a download job safe to read from the UI.
type JobSnapshot struct {
	ID           int
	AnimeTitle   string
	EpisodeLabel string
	Mode         string
	ProviderName string
	Status       Status
	Percent      float64
	BytesDone    int64
	TotalBytes   int64
	SpeedBPS     float64
	OutputPath   string
	SubtitlePath string
	Error        string
	Paused       bool
}

type job struct {
	id           int
	req          JobRequest
	providerName string
	status       Status
	percent      float64
	bytesDone    int64
	totalBytes   int64
	speedBPS     float64
	outputPath   string
	subtitlePath string
	errMsg       string

	paused    bool
	cancelled bool
	cancelFn  context.CancelFunc
}

func (j *job) snapshot() JobSnapshot {
	return JobSnapshot{
		ID:           j.id,
		AnimeTitle:   j.req.AnimeTitle,
		EpisodeLabel: j.req.EpisodeLabel,
		Mode:         j.req.Mode,
		ProviderName: j.providerName,
		Status:       j.status,
		Percent:      j.percent,
		BytesDone:    j.bytesDone,
		TotalBytes:   j.totalBytes,
		SpeedBPS:     j.speedBPS,
		OutputPath:   j.outputPath,
		SubtitlePath: j.subtitlePath,
		Error:        j.errMsg,
		Paused:       j.paused,
	}
}

// Options configures a Manager instance.
type Options struct {
	BaseDir   string
	ToCWD     bool
	UseFFmpeg bool
	Client    *http.Client
	Resolve   ResolveFunc
}

// Manager coordinates queued episode downloads with pause, resume, and cancel.
type Manager struct {
	mu        sync.Mutex
	jobs      []*job
	nextID    int
	baseDir   string
	toCWD     bool
	useFFmpeg bool
	client    *http.Client
	resolve   ResolveFunc

	rootCtx    context.Context
	rootCancel context.CancelFunc
	workCh     chan *job
	wg         sync.WaitGroup
}

// NewManager creates and starts a background download Manager.
func NewManager(opts Options) *Manager {
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 0} // streaming downloads are bounded by context
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		baseDir:    opts.BaseDir,
		toCWD:      opts.ToCWD,
		useFFmpeg:  opts.UseFFmpeg,
		client:     client,
		resolve:    opts.Resolve,
		rootCtx:    ctx,
		rootCancel: cancel,
		workCh:     make(chan *job, 128),
	}
	m.wg.Add(1)
	go m.worker()
	return m
}

// Close cancels active downloads and waits for the worker to exit.
func (m *Manager) Close() {
	m.rootCancel()
	m.wg.Wait()
}

// UpdateOutputConfig updates the download destination directory and CWD flag for future jobs.
func (m *Manager) UpdateOutputConfig(baseDir string, toCWD bool) {
	m.mu.Lock()
	m.baseDir = baseDir
	m.toCWD = toCWD
	m.mu.Unlock()
}

// OutputConfig returns the configured download directory and CWD flag.
func (m *Manager) OutputConfig() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.baseDir, m.toCWD
}

// Enqueue adds an episode to the download queue and returns its job ID.
func (m *Manager) Enqueue(req JobRequest) int {
	if req.EpisodeLabel == "" {
		req.EpisodeLabel = fmt.Sprintf("%d", req.EpisodeNumber)
	}
	if req.Mode != "dub" {
		req.Mode = "sub"
	}

	m.mu.Lock()
	m.nextID++
	j := &job{
		id:           m.nextID,
		req:          req,
		providerName: req.ProviderName,
		status:       StatusQueued,
	}
	m.jobs = append(m.jobs, j)
	m.mu.Unlock()

	select {
	case m.workCh <- j:
	case <-m.rootCtx.Done():
	}
	return j.id
}

// PauseToggle toggles pause on a queued or active job.
func (m *Manager) PauseToggle(jobID int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.id == jobID {
			if j.status != StatusDownloading && j.status != StatusPaused {
				return false
			}
			j.paused = !j.paused
			if j.paused {
				j.status = StatusPaused
				j.speedBPS = 0
			} else {
				j.status = StatusDownloading
			}
			return true
		}
	}
	return false
}

// Cancel cancels a queued or active job.
func (m *Manager) Cancel(jobID int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.id == jobID {
			if j.status == StatusDone || j.status == StatusFailed || j.status == StatusCancelled {
				return false
			}
			j.cancelled = true
			j.paused = false
			j.speedBPS = 0
			if j.cancelFn != nil {
				// Let runJob transition to StatusCancelled after download cleanup (.part removal) finishes.
				j.cancelFn()
			} else {
				j.status = StatusCancelled
			}
			return true
		}
	}
	return false
}

// ClearFinished removes completed, failed, and cancelled jobs from the list.
func (m *Manager) ClearFinished() {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.jobs[:0]
	for _, j := range m.jobs {
		switch j.status {
		case StatusDone, StatusFailed, StatusCancelled:
			continue
		default:
			kept = append(kept, j)
		}
	}
	m.jobs = kept
}

// Snapshots returns immutable copies of all jobs in queue order.
func (m *Manager) Snapshots() []JobSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]JobSnapshot, len(m.jobs))
	for i, j := range m.jobs {
		out[i] = j.snapshot()
	}
	return out
}

// ActiveSnapshot returns the currently active (resolving/downloading/paused) job, if any.
func (m *Manager) ActiveSnapshot() (JobSnapshot, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.status == StatusResolving || j.status == StatusDownloading || j.status == StatusPaused {
			return j.snapshot(), true
		}
	}
	return JobSnapshot{}, false
}

func (m *Manager) worker() {
	defer m.wg.Done()
	for {
		select {
		case <-m.rootCtx.Done():
			return
		case j := <-m.workCh:
			m.runJob(j)
		}
	}
}

func (m *Manager) runJob(j *job) {
	m.mu.Lock()
	if j.cancelled {
		m.mu.Unlock()
		return
	}
	jobCtx, cancel := context.WithCancel(m.rootCtx)
	j.cancelFn = cancel
	j.status = StatusResolving
	resolveFn := m.resolve
	baseDir := m.baseDir
	toCWD := m.toCWD
	useFFmpeg := m.useFFmpeg
	m.mu.Unlock()

	defer func() {
		cancel()
		m.mu.Lock()
		j.cancelFn = nil
		m.mu.Unlock()
	}()

	if resolveFn == nil {
		m.markFailed(j, errors.New("no stream resolver configured"))
		return
	}

	stream, err := resolveFn(jobCtx, j.req)
	if err != nil {
		if errors.Is(err, context.Canceled) || m.isCancelled(j) {
			m.markCancelled(j)
			return
		}
		m.markFailed(j, err)
		return
	}
	if stream.URL == "" {
		m.markFailed(j, errors.New("provider returned empty stream URL"))
		return
	}

	dstPath, err := OutputPath(baseDir, toCWD, j.req.AnimeTitle, j.req.EpisodeLabel, j.req.Mode, ".mp4")
	if err != nil {
		m.markFailed(j, err)
		return
	}

	m.mu.Lock()
	if j.cancelled {
		m.mu.Unlock()
		return
	}
	if stream.ProviderName != "" {
		j.providerName = stream.ProviderName
	}
	j.outputPath = dstPath
	j.status = StatusDownloading
	m.mu.Unlock()

	waitIfPaused := func(ctx context.Context) error {
		for {
			m.mu.Lock()
			paused := j.paused
			cancelled := j.cancelled
			m.mu.Unlock()
			if cancelled {
				return context.Canceled
			}
			if !paused {
				return ctx.Err()
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}

	onProgress := func(u progressUpdate) {
		m.mu.Lock()
		j.percent = u.percent
		j.bytesDone = u.bytesDone
		j.totalBytes = u.totalSize
		j.speedBPS = u.speedBPS
		m.mu.Unlock()
	}

	finalPath := dstPath
	if isHLSURL(stream.URL) {
		finalPath, err = downloadHLS(jobCtx, m.client, stream, dstPath, j.req.Quality, useFFmpeg, waitIfPaused, onProgress)
	} else {
		err = downloadDirect(jobCtx, m.client, stream, dstPath, waitIfPaused, onProgress)
	}

	if err != nil {
		if errors.Is(err, context.Canceled) || m.isCancelled(j) {
			m.markCancelled(j)
			return
		}
		m.markFailed(j, err)
		return
	}

	subPath := downloadSubtitle(jobCtx, m.client, stream, finalPath)

	m.mu.Lock()
	j.outputPath = finalPath
	j.subtitlePath = subPath
	j.percent = 1.0
	j.speedBPS = 0
	j.status = StatusDone
	m.mu.Unlock()
}

func (m *Manager) isCancelled(j *job) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return j.cancelled
}

func (m *Manager) markCancelled(j *job) {
	m.mu.Lock()
	j.status = StatusCancelled
	j.speedBPS = 0
	m.mu.Unlock()
}

func (m *Manager) markFailed(j *job, err error) {
	m.mu.Lock()
	j.status = StatusFailed
	j.speedBPS = 0
	j.errMsg = err.Error()
	m.mu.Unlock()
}
