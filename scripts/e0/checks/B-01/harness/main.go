// Command e0b01 is the CI harness for E0 check B-01 (River on PostgreSQL).
//
// It is check code, not product code: it exercises the real River library and a
// real PostgreSQL database to prove the properties required by the E0 plan:
//
//  1. idempotent enqueue: a duplicate unique job is not inserted
//  2. retries: a failing job is retried and completes on a later attempt
//  3. cancellation: a running job can be cancelled and observes cancellation
//  4. recovery after kill -9: an interrupted job is rescued and completed
//  5. organization isolation: jobs of one schema are invisible to another
//  6. concurrency limits: a queue's MaxWorkers is respected
//
// The binary runs all scenarios in one process. The kill -9 scenario re-executes
// the same binary as a separate worker process and kills it with SIGKILL, which
// is the only way to prove crash recovery rather than simulating it.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"
)

const (
	queueDefault  = "e0_default"
	queueCrash    = "e0_crash"
	queueConc     = "e0_conc"
	queueOrgA     = "e0_org_a"
	queueOrgB     = "e0_org_b"
	kindIdempotent = "e0_idempotent"
	kindFlaky      = "e0_flaky"
	kindLong       = "e0_long"
	kindCrash      = "e0_crash_job"
	kindIsolation  = "e0_isolation"
	kindConcurrent = "e0_concurrent"
)

var failures int32

func ok(format string, args ...any) {
	fmt.Printf("B-01: OK: "+format+"\n", args...)
}

func fail(format string, args ...any) {
	atomic.AddInt32(&failures, 1)
	fmt.Fprintf(os.Stderr, "B-01: FAIL: "+format+"\n", args...)
}

func mustDBURL() string {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "B-01: FAIL: DATABASE_URL is not set")
		os.Exit(2)
	}
	return url
}

func poolFor(ctx context.Context, url string, searchPath string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if searchPath != "" {
		cfg.ConnConfig.RuntimeParams["search_path"] = searchPath
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

type clientBundle struct {
	client *river.Client[pgx.Tx]
	started bool
}

func newClient(ctx context.Context, pool *pgxpool.Pool, schema string, queues map[string]river.QueueConfig, workers *river.Workers, rescueAfter time.Duration) (*clientBundle, error) {
	config := &river.Config{
		Queues:  queues,
		Workers: workers,
		Schema:  schema,
	}
	if rescueAfter > 0 {
		config.RescueStuckJobsAfter = rescueAfter
		// River requires RescueStuckJobsAfter > JobTimeout, and the default
		// JobTimeout is one minute, so the crash worker uses a short one.
		config.JobTimeout = rescueAfter / 2
	}
	client, err := river.NewClient(riverpgxv5.New(pool), config)
	if err != nil {
		return nil, err
	}
	if err := client.Start(ctx); err != nil {
		return nil, err
	}
	return &clientBundle{client: client, started: true}, nil
}

func (b *clientBundle) stop(ctx context.Context) {
	if !b.started {
		return
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	_ = b.client.Stop(stopCtx)
}

// newProducer builds an insert-only client: no queues and no workers, and it is
// deliberately not started (River requires queues and workers to start working).
func newProducer(ctx context.Context, pool *pgxpool.Pool, schema string) (*clientBundle, error) {
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Schema: schema})
	if err != nil {
		return nil, err
	}
	return &clientBundle{client: client}, nil
}

func waitState(ctx context.Context, client *river.Client[pgx.Tx], jobID int64, want rivertype.JobState, timeout time.Duration) (*rivertype.JobRow, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		row, err := client.JobGet(ctx, jobID)
		if err != nil {
			return nil, err
		}
		if row.State == want {
			return row, nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	row, err := client.JobGet(ctx, jobID)
	if err != nil {
		return nil, err
	}
	return row, fmt.Errorf("job %d did not reach state %q (last state %q)", jobID, want, row.State)
}

func countJobs(ctx context.Context, pool *pgxpool.Pool, schema string, kind string) (int, error) {
	query := "SELECT count(*) FROM river_job WHERE kind = $1"
	if schema != "" {
		query = fmt.Sprintf("SELECT count(*) FROM %s.river_job WHERE kind = $1", schema)
	}
	var count int
	err := pool.QueryRow(ctx, query, kind).Scan(&count)
	return count, err
}

// --- job args and workers -------------------------------------------------

type IdempotentArgs struct {
	Tenant string `json:"tenant"`
	Key    string `json:"key"`
}

func (IdempotentArgs) Kind() string { return kindIdempotent }

type idleWorker struct {
	river.WorkerDefaults[IdempotentArgs]
}

func (w *idleWorker) Work(ctx context.Context, job *river.Job[IdempotentArgs]) error { return nil }

type FlakyArgs struct {
	FailuresBeforeSuccess int `json:"failures_before_success"`
}

func (FlakyArgs) Kind() string { return kindFlaky }

type flakyWorker struct {
	river.WorkerDefaults[FlakyArgs]
}

func (w *flakyWorker) Work(ctx context.Context, job *river.Job[FlakyArgs]) error {
	if job.Attempt <= job.Args.FailuresBeforeSuccess {
		return fmt.Errorf("transient failure on attempt %d", job.Attempt)
	}
	return nil
}

type LongArgs struct {
	SleepSeconds int `json:"sleep_seconds"`
}

func (LongArgs) Kind() string { return kindLong }

type longWorker struct {
	river.WorkerDefaults[LongArgs]

	started     atomic.Bool
	cancelledAt atomic.Bool
	cancelSeen  chan struct{}
}

func newLongWorker() *longWorker {
	return &longWorker{cancelSeen: make(chan struct{})}
}

func (w *longWorker) Work(ctx context.Context, job *river.Job[LongArgs]) error {
	w.started.Store(true)
	timer := time.NewTimer(time.Duration(job.Args.SleepSeconds) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		w.cancelledAt.Store(true)
		close(w.cancelSeen)
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type CrashArgs struct {
	FirstSleepSeconds int `json:"first_sleep_seconds"`
	RetrySleepSeconds int `json:"retry_sleep_seconds"`
}

func (CrashArgs) Kind() string { return kindCrash }

type crashWorker struct {
	river.WorkerDefaults[CrashArgs]
}

func (w *crashWorker) Work(ctx context.Context, job *river.Job[CrashArgs]) error {
	if job.Attempt <= 1 {
		// The parent process kills this worker while the job is running.
		time.Sleep(time.Duration(job.Args.FirstSleepSeconds) * time.Second)
		return nil
	}
	time.Sleep(time.Duration(job.Args.RetrySleepSeconds) * time.Second)
	return nil
}

type IsolationArgs struct {
	Tenant string `json:"tenant"`
}

func (IsolationArgs) Kind() string { return kindIsolation }

type isolationWorker struct {
	river.WorkerDefaults[IsolationArgs]
}

func (w *isolationWorker) Work(ctx context.Context, job *river.Job[IsolationArgs]) error { return nil }

type ConcurrentArgs struct {
	Index int `json:"index"`
}

func (ConcurrentArgs) Kind() string { return kindConcurrent }

type concurrentWorker struct {
	river.WorkerDefaults[ConcurrentArgs]

	current atomic.Int32
	maxSeen atomic.Int32
	done    atomic.Int32
	total   int32
}

func (w *concurrentWorker) Work(ctx context.Context, job *river.Job[ConcurrentArgs]) error {
	now := w.current.Add(1)
	for {
		max := w.maxSeen.Load()
		if now <= max || w.maxSeen.CompareAndSwap(max, now) {
			break
		}
	}
	time.Sleep(400 * time.Millisecond)
	w.current.Add(-1)
	if w.done.Add(1) == w.total {
		close(doneSignal)
	}
	return nil
}

var doneSignal = make(chan struct{})

// --- scenarios ------------------------------------------------------------

func scenarioIdempotent(ctx context.Context, pool *pgxpool.Pool) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &idleWorker{})
	bundle, err := newClient(ctx, pool, "", map[string]river.QueueConfig{queueDefault: {MaxWorkers: 2}}, workers, 0)
	if err != nil {
		fail("idempotent enqueue: cannot start the client: %v", err)
		return
	}
	defer bundle.stop(ctx)

	args := IdempotentArgs{Tenant: "org-a", Key: "operation-42"}
	opts := &river.InsertOpts{Queue: queueDefault, UniqueOpts: river.UniqueOpts{ByArgs: true, ByQueue: true}}
	first, err := bundle.client.Insert(ctx, args, opts)
	if err != nil {
		fail("idempotent enqueue: first insert failed: %v", err)
		return
	}
	second, err := bundle.client.Insert(ctx, args, opts)
	if err != nil {
		fail("idempotent enqueue: duplicate insert returned an error instead of a skip: %v", err)
		return
	}
	if first.UniqueSkippedAsDuplicate {
		fail("idempotent enqueue: the first insert was reported as a duplicate")
		return
	}
	if !second.UniqueSkippedAsDuplicate {
		fail("idempotent enqueue: the duplicate insert was not skipped")
		return
	}
	if second.Job.ID != first.Job.ID {
		fail("idempotent enqueue: the duplicate produced another job id %d (expected %d)", second.Job.ID, first.Job.ID)
		return
	}
	if _, err := waitState(ctx, bundle.client, first.Job.ID, rivertype.JobStateCompleted, 60*time.Second); err != nil {
		fail("idempotent enqueue: the job did not complete: %v", err)
		return
	}
	count, err := countJobs(ctx, pool, "", kindIdempotent)
	if err != nil {
		fail("idempotent enqueue: cannot count rows: %v", err)
		return
	}
	if count != 1 {
		fail("idempotent enqueue: %d rows stored for one logical operation (expected 1)", count)
		return
	}
	ok("idempotent enqueue: duplicate unique insert skipped, exactly one job executed (job %d)", first.Job.ID)
}

func scenarioRetries(ctx context.Context, pool *pgxpool.Pool) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &flakyWorker{})
	bundle, err := newClient(ctx, pool, "", map[string]river.QueueConfig{queueDefault: {MaxWorkers: 2}}, workers, 0)
	if err != nil {
		fail("retries: cannot start the client: %v", err)
		return
	}
	defer bundle.stop(ctx)

	insert, err := bundle.client.Insert(ctx, FlakyArgs{FailuresBeforeSuccess: 2}, &river.InsertOpts{Queue: queueDefault, MaxAttempts: 5})
	if err != nil {
		fail("retries: insert failed: %v", err)
		return
	}
	row, err := waitState(ctx, bundle.client, insert.Job.ID, rivertype.JobStateCompleted, 120*time.Second)
	if err != nil {
		fail("retries: the job did not complete after retries: %v", err)
		return
	}
	if row.Attempt != 3 {
		fail("retries: job completed on attempt %d (expected 3)", row.Attempt)
		return
	}
	if len(row.Errors) != 2 {
		fail("retries: %d recorded attempt errors (expected 2)", len(row.Errors))
		return
	}
	ok("retries: job failed twice, was retried and completed on attempt %d with %d recorded errors", row.Attempt, len(row.Errors))
}

func scenarioCancellation(ctx context.Context, pool *pgxpool.Pool) {
	worker := newLongWorker()
	workers := river.NewWorkers()
	river.AddWorker(workers, worker)
	bundle, err := newClient(ctx, pool, "", map[string]river.QueueConfig{queueDefault: {MaxWorkers: 4}}, workers, 0)
	if err != nil {
		fail("cancellation: cannot start the client: %v", err)
		return
	}
	defer bundle.stop(ctx)

	insert, err := bundle.client.Insert(ctx, LongArgs{SleepSeconds: 300}, &river.InsertOpts{Queue: queueDefault})
	if err != nil {
		fail("cancellation: insert failed: %v", err)
		return
	}
	deadline := time.Now().Add(60 * time.Second)
	for !worker.started.Load() && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if !worker.started.Load() {
		fail("cancellation: the job never started")
		return
	}
	if _, err := bundle.client.JobCancel(ctx, insert.Job.ID); err != nil {
		fail("cancellation: JobCancel failed: %v", err)
		return
	}
	row, err := waitState(ctx, bundle.client, insert.Job.ID, rivertype.JobStateCancelled, 60*time.Second)
	if err != nil {
		fail("cancellation: %v", err)
		return
	}
	select {
	case <-worker.cancelSeen:
	case <-time.After(30 * time.Second):
		fail("cancellation: the running job did not observe context cancellation")
		return
	}
	ok("cancellation: running job %d was cancelled (state %q) and the worker observed cancellation", row.ID, row.State)
}

func startWorkerProcess(ctx context.Context, dbURL string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, "worker")
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func killProcess(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill() // SIGKILL: no graceful shutdown, exactly the crash case
	_, _ = cmd.Process.Wait()
}

// scenarioCrashRecovery starts a separate worker process, kills it with SIGKILL
// while the job is running, then starts a fresh worker. River's stuck-job rescue
// must return the interrupted job to the queue and the new worker must finish it.
func scenarioCrashRecovery(ctx context.Context, pool *pgxpool.Pool, dbURL string) {
	producer, err := newProducer(ctx, pool, "")
	if err != nil {
		fail("crash recovery: cannot start the producer client: %v", err)
		return
	}
	defer producer.stop(ctx)
	insert, err := producer.client.Insert(ctx, CrashArgs{FirstSleepSeconds: 300, RetrySleepSeconds: 1}, &river.InsertOpts{Queue: queueCrash, MaxAttempts: 5})
	if err != nil {
		fail("crash recovery: insert failed: %v", err)
		return
	}
	jobID := insert.Job.ID

	firstWorker, err := startWorkerProcess(ctx, dbURL)
	if err != nil {
		fail("crash recovery: cannot start the first worker process: %v", err)
		return
	}
	defer killProcess(firstWorker)

	deadline := time.Now().Add(90 * time.Second)
	for {
		row, err := producer.client.JobGet(ctx, jobID)
		if err != nil {
			fail("crash recovery: cannot read the job: %v", err)
			killProcess(firstWorker)
			return
		}
		if row.State == rivertype.JobStateRunning {
			break
		}
		if time.Now().After(deadline) {
			fail("crash recovery: the job was not picked up by the first worker (state %q)", row.State)
			killProcess(firstWorker)
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	killProcess(firstWorker)
	ok("crash recovery: worker process was killed with SIGKILL while job %d was running", jobID)

	secondWorker, err := startWorkerProcess(ctx, dbURL)
	if err != nil {
		fail("crash recovery: cannot start the recovery worker process: %v", err)
		return
	}
	defer killProcess(secondWorker)

	row, err := waitState(ctx, producer.client, jobID, rivertype.JobStateCompleted, 180*time.Second)
	if err != nil {
		fail("crash recovery: the interrupted job was not recovered: %v", err)
		return
	}
	if row.Attempt < 2 {
		fail("crash recovery: the job completed with attempt %d, so it was not re-executed after the crash", row.Attempt)
		return
	}
	ok("crash recovery: interrupted job %d was rescued and completed on attempt %d", row.ID, row.Attempt)
}

func scenarioIsolation(ctx context.Context, dbURL string) {
	admin, err := poolFor(ctx, dbURL, "")
	if err != nil {
		fail("organization isolation: cannot connect: %v", err)
		return
	}
	defer admin.Close()
	for _, schema := range []string{"org_a", "org_b"} {
		if _, err := admin.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+schema); err != nil {
			fail("organization isolation: cannot create schema %s: %v", schema, err)
			return
		}
	}
	poolA, err := poolFor(ctx, dbURL, "org_a")
	if err != nil {
		fail("organization isolation: cannot open the org_a pool: %v", err)
		return
	}
	defer poolA.Close()
	poolB, err := poolFor(ctx, dbURL, "org_b")
	if err != nil {
		fail("organization isolation: cannot open the org_b pool: %v", err)
		return
	}
	defer poolB.Close()
	if err := migrate(ctx, poolA); err != nil {
		fail("organization isolation: cannot migrate org_a: %v", err)
		return
	}
	if err := migrate(ctx, poolB); err != nil {
		fail("organization isolation: cannot migrate org_b: %v", err)
		return
	}

	workersA := river.NewWorkers()
	river.AddWorker(workersA, &isolationWorker{})
	clientA, err := newClient(ctx, poolA, "org_a", map[string]river.QueueConfig{queueOrgA: {MaxWorkers: 1}}, workersA, 0)
	if err != nil {
		fail("organization isolation: cannot start the org_a client: %v", err)
		return
	}
	defer clientA.stop(ctx)
	clientB, err := newProducer(ctx, poolB, "org_b")
	if err != nil {
		fail("organization isolation: cannot start the org_b client: %v", err)
		return
	}
	defer clientB.stop(ctx)

	insertA, err := clientA.client.Insert(ctx, IsolationArgs{Tenant: "org-a"}, &river.InsertOpts{Queue: queueOrgA})
	if err != nil {
		fail("organization isolation: insert in org_a failed: %v", err)
		return
	}
	if _, err := waitState(ctx, clientA.client, insertA.Job.ID, rivertype.JobStateCompleted, 60*time.Second); err != nil {
		fail("organization isolation: the org_a job did not complete: %v", err)
		return
	}
	if _, err := clientB.client.JobGet(ctx, insertA.Job.ID); err == nil {
		fail("organization isolation: org_b sees the org_a job %d", insertA.Job.ID)
		return
	}
	countB, err := countJobs(ctx, poolB, "org_b", kindIsolation)
	if err != nil {
		fail("organization isolation: cannot count org_b rows: %v", err)
		return
	}
	if countB != 0 {
		fail("organization isolation: org_b stored %d org_a jobs", countB)
		return
	}
	insertB, err := clientB.client.Insert(ctx, IsolationArgs{Tenant: "org-b"}, &river.InsertOpts{Queue: queueOrgB})
	if err != nil {
		fail("organization isolation: insert in org_b failed: %v", err)
		return
	}
	countA, err := countJobs(ctx, poolA, "org_a", kindIsolation)
	if err != nil {
		fail("organization isolation: cannot count org_a rows: %v", err)
		return
	}
	if countA != 1 {
		fail("organization isolation: org_a has %d jobs (expected only its own)", countA)
		return
	}
	// Each schema has its own river_job table and sequence, so the same numeric id
	// can exist in both. The row resolved for that id must still be the caller's own.
	rowFromA, err := clientA.client.JobGet(ctx, insertB.Job.ID)
	if err != nil {
		fail("organization isolation: org_a cannot read its own job %d: %v", insertB.Job.ID, err)
		return
	}
	rowFromB, err := clientB.client.JobGet(ctx, insertA.Job.ID)
	if err != nil {
		fail("organization isolation: org_b cannot read its own job %d: %v", insertA.Job.ID, err)
		return
	}
	if !strings.Contains(string(rowFromA.EncodedArgs), `"org-a"`) {
		fail("organization isolation: org_a job %d resolves to foreign args %s", insertB.Job.ID, rowFromA.EncodedArgs)
		return
	}
	if !strings.Contains(string(rowFromB.EncodedArgs), `"org-b"`) {
		fail("organization isolation: org_b job %d resolves to foreign args %s", insertA.Job.ID, rowFromB.EncodedArgs)
		return
	}
	ok("organization isolation: schema-scoped clients resolve only their own rows (same id %d -> org-a vs org-b args)", insertA.Job.ID)
}

func scenarioConcurrency(ctx context.Context, pool *pgxpool.Pool) {
	const jobs = 3
	worker := &concurrentWorker{total: jobs}
	workers := river.NewWorkers()
	river.AddWorker(workers, worker)
	bundle, err := newClient(ctx, pool, "", map[string]river.QueueConfig{queueConc: {MaxWorkers: 1}}, workers, 0)
	if err != nil {
		fail("concurrency limit: cannot start the client: %v", err)
		return
	}
	defer bundle.stop(ctx)

	for i := 0; i < jobs; i++ {
		if _, err := bundle.client.Insert(ctx, ConcurrentArgs{Index: i}, &river.InsertOpts{Queue: queueConc}); err != nil {
			fail("concurrency limit: insert %d failed: %v", i, err)
			return
		}
	}
	select {
	case <-doneSignal:
	case <-time.After(120 * time.Second):
		fail("concurrency limit: jobs did not finish in time")
		return
	}
	if max := worker.maxSeen.Load(); max != 1 {
		fail("concurrency limit: MaxWorkers=1 but %d jobs ran concurrently", max)
		return
	}
	ok("concurrency limit: MaxWorkers=1 on the queue was respected (%d jobs, max concurrency 1)", jobs)
}

// runWorker is the child-process mode used by the crash-recovery scenario.
func runWorker() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	pool, err := poolFor(ctx, mustDBURL(), "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "B-01: worker: cannot connect: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()
	workers := river.NewWorkers()
	river.AddWorker(workers, &crashWorker{})
	bundle, err := newClient(ctx, pool, "", map[string]river.QueueConfig{queueCrash: {MaxWorkers: 1}}, workers, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "B-01: worker: cannot start: %v\n", err)
		os.Exit(1)
	}
	<-ctx.Done()
	bundle.stop(ctx)
}

func main() {
	ctx := context.Background()
	if len(os.Args) > 1 && os.Args[1] == "worker" {
		runWorker()
		return
	}

	dbURL := mustDBURL()
	pool, err := poolFor(ctx, dbURL, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "B-01: FAIL: cannot connect to PostgreSQL: %v\n", err)
		os.Exit(2)
	}
	defer pool.Close()
	if err := migrate(ctx, pool); err != nil {
		fmt.Fprintf(os.Stderr, "B-01: FAIL: cannot migrate the River schema: %v\n", err)
		os.Exit(2)
	}
	ok("River schema migrated on PostgreSQL %s", serverVersion(ctx, pool))

	scenarioIdempotent(ctx, pool)
	scenarioRetries(ctx, pool)
	scenarioCancellation(ctx, pool)
	scenarioConcurrency(ctx, pool)
	scenarioCrashRecovery(ctx, pool, dbURL)
	scenarioIsolation(ctx, dbURL)

	if got := atomic.LoadInt32(&failures); got != 0 {
		fmt.Fprintf(os.Stderr, "B-01: FAIL: %d scenario(s) failed\n", got)
		os.Exit(1)
	}
	fmt.Println("B-01: PASS: idempotent enqueue, retries, cancellation, crash recovery, organization isolation and concurrency limits verified")
}

func serverVersion(ctx context.Context, pool *pgxpool.Pool) string {
	var version string
	if err := pool.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil {
		return "unknown"
	}
	return version
}
