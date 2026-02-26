package riotclient

import (
	"context"
	"sync"
)

// ─── Types ────────────────────────────────────────────────────────────────────

// Job is the input to the worker pool: one Riot account to resolve.
type Job struct {
	Username string // bio.gg username — used to write back to DynamoDB
	GameName string // Riot gameName  (e.g. "Faker")
	TagLine  string // Riot tagLine   (e.g. "KR1")
}

// Result is the output of processing a Job.
// Err is non-nil when the API call failed; Account is nil in that case.
type Result struct {
	Job     Job
	Account *Account
	Err     error
}

// ─── WorkerPool ───────────────────────────────────────────────────────────────

// WorkerPool manages a fixed number of goroutines that process Jobs
// concurrently, all sharing the same rate-limited *Client.
//
// Concurrency pattern used here: fan-out / fan-in via channels.
//
//	Submit()  ──→  jobs channel  ──→  N workers  ──→  results channel  ──→  Results()
//
// The channel buffer (2× workers) lets the producer (Submit) stay slightly
// ahead of the consumers (workers) without blocking — smoothing out uneven
// submission rates.
type WorkerPool struct {
	workers int
	jobs    chan Job
	results chan Result
	client  *Client
	wg      sync.WaitGroup
}

// NewWorkerPool creates a pool with `workers` goroutines.
// Call Start before submitting jobs.
func NewWorkerPool(workers int, client *Client) *WorkerPool {
	return &WorkerPool{
		workers: workers,
		jobs:    make(chan Job, workers*2),    // buffer = 2× workers
		results: make(chan Result, workers*2), // buffer = 2× workers
		client:  client,
	}
}

// Start launches all worker goroutines.
//
// The provided context controls the pool lifetime:
//   - cancel ctx → workers stop after finishing their current job.
//   - The results channel is closed automatically once all workers exit,
//     so range-over-results terminates cleanly without an explicit signal.
func (wp *WorkerPool) Start(ctx context.Context) {
	for i := 0; i < wp.workers; i++ {
		wp.wg.Add(1)
		go wp.worker(ctx)
	}

	// Closer goroutine: waits for all workers to finish, then closes results.
	// This is the canonical Go pattern for signalling "no more values" to
	// consumers that are ranging over the channel.
	go func() {
		wp.wg.Wait()
		close(wp.results)
	}()
}

// worker is the body of each goroutine.  It reads Jobs from wp.jobs and sends
// Results to wp.results until the jobs channel is closed or ctx is cancelled.
//
// The double-select pattern:
//  1. Outer select — allows immediate exit when ctx is cancelled even while
//     waiting for the next job.
//  2. Inner select on results send — prevents a goroutine from blocking
//     forever trying to write a result if ctx was cancelled mid-send.
func (wp *WorkerPool) worker(ctx context.Context) {
	defer wp.wg.Done()

	for {
		select {
		case <-ctx.Done():
			return

		case job, ok := <-wp.jobs:
			if !ok { // channel closed by Shutdown()
				return
			}

			result := wp.process(ctx, job)

			select {
			case wp.results <- result:
			case <-ctx.Done():
				return
			}
		}
	}
}

// process performs the actual Riot API call for one Job.
// It is intentionally a separate method so it can be unit-tested with a mock
// client without running the full goroutine machinery.
func (wp *WorkerPool) process(ctx context.Context, job Job) Result {
	account, err := wp.client.GetAccount(ctx, job.GameName, job.TagLine)
	return Result{Job: job, Account: account, Err: err}
}

// Submit enqueues a Job for processing.  It blocks when the internal buffer
// is full (back-pressure: producer slows down to match workers).
// Do NOT call after Shutdown().
func (wp *WorkerPool) Submit(job Job) {
	wp.jobs <- job
}

// Results returns a read-only channel of processed Results.
// Consume it concurrently with Submit, or after Shutdown().
// The channel is closed automatically when all workers finish.
//
// Typical usage:
//
//	pool.Start(ctx)
//	go func() {
//	    for _, j := range jobs { pool.Submit(j) }
//	    pool.Shutdown()
//	}()
//	for result := range pool.Results() {
//	    // handle result
//	}
func (wp *WorkerPool) Results() <-chan Result {
	return wp.results
}

// Shutdown closes the jobs channel (workers drain remaining jobs then exit)
// and waits for all workers to finish.  After Shutdown returns it is safe to
// range over Results() — the channel will be closed when the last worker exits.
func (wp *WorkerPool) Shutdown() {
	close(wp.jobs)
	wp.wg.Wait()
}
