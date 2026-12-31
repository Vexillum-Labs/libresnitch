package server

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	configPkg "github.com/Vexillum-Labs/libresnitch/internal/config"
	pb "github.com/Vexillum-Labs/libresnitch/proto"
)

func newTestServer() *Server {
	return New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
}

func makeConn(id uint64) *core.Connection {
	return &core.Connection{
		ID:       id,
		Protocol: core.TCP,
		SrcIP:    net.ParseIP("192.168.1.10"),
		SrcPort:  uint16(40000 + (id % 20000)),
		DstIP:    net.ParseIP(fmt.Sprintf("93.184.%d.%d", (id/256)%256, id%256)),
		DstPort:  443,
		DstHost:  fmt.Sprintf("host-%d.example.com", id%100),
		Process: &core.ProcessInfo{
			Comm:    fmt.Sprintf("process-%d", id%10),
			Path:    fmt.Sprintf("/usr/bin/process-%d", id%10),
			PID:     int32(1000 + id%500),
			CmdLine: fmt.Sprintf("process-%d --flag", id%10),
		},
	}
}

func BenchmarkRecordConnection(b *testing.B) {
	s := newTestServer()
	conn := makeConn(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		conn.ID = uint64(i)
		s.RecordConnection(conn, core.VerdictAllow, "bench-rule")
	}
}

func BenchmarkGetConnections100(b *testing.B) {
	s := newTestServer()
	for i := 0; i < 10000; i++ {
		s.RecordConnection(makeConn(uint64(i)), core.VerdictAllow, "bench")
	}
	req := &pb.GetConnectionsRequest{Limit: 100}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.GetConnections(context.Background(), req)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetConnections50000(b *testing.B) {
	s := newTestServer()
	for i := 0; i < 50000; i++ {
		s.RecordConnection(makeConn(uint64(i)), core.VerdictAllow, "bench")
	}
	req := &pb.GetConnectionsRequest{Limit: 50000}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.GetConnections(context.Background(), req)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestConcurrentRecordAndGet(t *testing.T) {
	s := newTestServer()
	var wg sync.WaitGroup
	done := make(chan struct{})

	// Writer goroutines
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				select {
				case <-done:
					return
				default:
					id := uint64(workerID*1000 + i)
					s.RecordConnection(makeConn(id), core.VerdictAllow, "concurrent-rule")
				}
			}
		}(w)
	}

	// Reader goroutines
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				select {
				case <-done:
					return
				default:
					_, err := s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 100})
					if err != nil {
						t.Errorf("GetConnections during concurrent write: %v", err)
						return
					}
				}
			}
		}()
	}

	wg.Wait()
	close(done)

	s.historyMu.RLock()
	count := len(s.history)
	s.historyMu.RUnlock()

	if count == 0 {
		t.Fatal("no connections recorded during concurrent test")
	}
	if count > maxHistory {
		t.Fatalf("history exceeded max: %d > %d", count, maxHistory)
	}
}

func TestConcurrentSubscribeAndBroadcast(t *testing.T) {
	s := newTestServer()
	var wg sync.WaitGroup

	// Simulate subscribers reading from channels
	for i := 0; i < 10; i++ {
		ch := make(chan *pb.Event, 64)
		s.mu.Lock()
		s.nextSubID++
		s.subscribers[s.nextSubID] = ch
		s.mu.Unlock()

		wg.Add(1)
		go func(c chan *pb.Event) {
			defer wg.Done()
			count := 0
			timeout := time.After(2 * time.Second)
			for {
				select {
				case _, ok := <-c:
					if !ok {
						return
					}
					count++
					if count >= 50 {
						return
					}
				case <-timeout:
					return
				}
			}
		}(ch)
	}

	// Broadcast connections
	for i := 0; i < 100; i++ {
		conn := makeConn(uint64(i))
		s.BroadcastDecided(conn, core.VerdictAllow, "test-rule")
	}

	wg.Wait()
}

func TestHistoryDoesNotGrowUnbounded(t *testing.T) {
	s := newTestServer()

	target := maxHistory + 5000
	for i := 0; i < target; i++ {
		s.RecordConnection(makeConn(uint64(i)), core.VerdictAllow, "")
	}

	s.historyMu.RLock()
	count := len(s.history)
	s.historyMu.RUnlock()

	if count != maxHistory {
		t.Fatalf("expected history capped at %d, got %d", maxHistory, count)
	}

	// Verify most recent connections are kept
	resp, err := s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(resp.Records))
	}
	lastID := resp.Records[0].Connection.Id
	expectedID := uint64(target - 1)
	if lastID != expectedID {
		t.Fatalf("expected most recent ID %d, got %d", expectedID, lastID)
	}
}

func TestGetConnectionsLimitAndOrder(t *testing.T) {
	s := newTestServer()

	for i := 0; i < 100; i++ {
		verdict := core.VerdictAllow
		if i%3 == 0 {
			verdict = core.VerdictDeny
		}
		s.RecordConnection(makeConn(uint64(i)), verdict, "filter-test")
	}

	// Test limit
	resp, err := s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Records) != 10 {
		t.Fatalf("expected 10, got %d", len(resp.Records))
	}

	// Most recent first
	if resp.Records[0].Connection.Id < resp.Records[9].Connection.Id {
		t.Fatal("expected most recent first (descending ID order)")
	}

	// All records
	resp, err = s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Records) != 100 {
		t.Fatalf("expected 100, got %d", len(resp.Records))
	}

	// Verify verdicts are recorded correctly
	allowCount, denyCount := 0, 0
	for _, r := range resp.Records {
		if r.Verdict == pb.Action_ACTION_ALLOW {
			allowCount++
		} else {
			denyCount++
		}
	}
	if denyCount == 0 || allowCount == 0 {
		t.Fatalf("expected mix of verdicts, got %d allow / %d deny", allowCount, denyCount)
	}
}

func TestRequestVerdictTimeout(t *testing.T) {
	s := newTestServer()
	conn := makeConn(999)

	start := time.Now()
	verdict := s.RequestVerdict(conn, 100*time.Millisecond)
	elapsed := time.Since(start)

	if verdict != core.VerdictDeny {
		t.Fatalf("expected default verdict (deny), got %v", verdict)
	}
	if elapsed < 90*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Fatalf("timeout took unexpected duration: %v", elapsed)
	}
}

func TestRequestVerdictSubmit(t *testing.T) {
	s := newTestServer()
	conn := makeConn(888)

	go func() {
		time.Sleep(50 * time.Millisecond)
		s.SubmitVerdict(context.Background(), &pb.Verdict{
			ConnectionId: 888,
			Action:       pb.Action_ACTION_ALLOW,
			Duration:     pb.Duration_DURATION_ONCE,
		})
	}()

	verdict := s.RequestVerdict(conn, 2*time.Second)
	if verdict != core.VerdictAllow {
		t.Fatalf("expected allow, got %v", verdict)
	}
}

func TestBroadcastDoesNotBlockOnSlowSubscriber(t *testing.T) {
	s := newTestServer()

	// Create a subscriber with a full channel (capacity 64)
	ch := make(chan *pb.Event, 64)
	s.mu.Lock()
	s.nextSubID++
	id := s.nextSubID
	s.subscribers[id] = ch
	s.mu.Unlock()

	// Fill the channel
	for i := 0; i < 64; i++ {
		ch <- &pb.Event{}
	}

	// Broadcasting should not block even though channel is full
	done := make(chan struct{})
	go func() {
		for i := 0; i < 100; i++ {
			s.BroadcastDecided(makeConn(uint64(i)), core.VerdictAllow, "test")
		}
		close(done)
	}()

	select {
	case <-done:
		// OK: broadcast didn't block
	case <-time.After(2 * time.Second):
		t.Fatal("broadcast blocked on full subscriber channel")
	}
}

func TestAdaptiveBatchIntervalDefault(t *testing.T) {
	s := newTestServer()
	s.batchMu.Lock()
	interval := s.adaptiveBatchInterval()
	s.batchMu.Unlock()

	if interval != 500*time.Millisecond {
		t.Fatalf("expected default 500ms, got %v", interval)
	}
}

func TestAdaptiveBatchIntervalScaling(t *testing.T) {
	s := newTestServer()

	// High rate: 1200 events / 6s = 200/s (> 100 threshold)
	s.batchMu.Lock()
	s.lastRateCheck = time.Now().Add(-6 * time.Second)
	s.eventCount = 1200
	interval := s.adaptiveBatchInterval()
	s.batchMu.Unlock()

	if interval != 2*time.Second {
		t.Fatalf("expected 2s for high rate (200/s), got %v", interval)
	}

	// Medium rate: 300 events / 6s = 50/s (> 10, <= 100)
	s.batchMu.Lock()
	s.lastRateCheck = time.Now().Add(-6 * time.Second)
	s.eventCount = 300
	interval = s.adaptiveBatchInterval()
	s.batchMu.Unlock()

	if interval != 1*time.Second {
		t.Fatalf("expected 1s for medium rate (50/s), got %v", interval)
	}

	// Low rate: 30 events / 6s = 5/s (<= 10)
	s.batchMu.Lock()
	s.lastRateCheck = time.Now().Add(-6 * time.Second)
	s.eventCount = 30
	interval = s.adaptiveBatchInterval()
	s.batchMu.Unlock()

	if interval != 500*time.Millisecond {
		t.Fatalf("expected 500ms for low rate (5/s), got %v", interval)
	}
}

func TestFlushBatchDelivers(t *testing.T) {
	s := newTestServer()

	ch := make(chan *pb.Event, 128)
	s.mu.Lock()
	s.nextSubID++
	s.subscribers[s.nextSubID] = ch
	s.mu.Unlock()

	for i := 0; i < 5; i++ {
		s.BroadcastDecided(makeConn(uint64(i)), core.VerdictAllow, "test")
	}

	// Force flush rather than waiting for the timer
	s.flushBatch()

	received := 0
	for {
		select {
		case <-ch:
			received++
		default:
			goto done
		}
	}
done:
	if received != 5 {
		t.Fatalf("expected 5 events flushed, got %d", received)
	}
}

func TestFlushBatchEmptyIsNoOp(t *testing.T) {
	s := newTestServer()

	ch := make(chan *pb.Event, 64)
	s.mu.Lock()
	s.nextSubID++
	s.subscribers[s.nextSubID] = ch
	s.mu.Unlock()

	s.flushBatch()

	select {
	case <-ch:
		t.Fatal("did not expect events from empty flush")
	default:
	}
}

func TestBatchTimerCreatedOnce(t *testing.T) {
	s := newTestServer()

	for i := 0; i < 10; i++ {
		s.BroadcastDecided(makeConn(uint64(i)), core.VerdictAllow, "test")
	}

	s.batchMu.Lock()
	timer := s.batchTimer
	eventCount := len(s.batchedEvents)
	s.batchMu.Unlock()

	if timer == nil {
		t.Fatal("expected batch timer to be set")
	}
	if eventCount != 10 {
		t.Fatalf("expected 10 batched events, got %d", eventCount)
	}

	timer.Stop()
}

func TestStatsCountersAccurate(t *testing.T) {
	s := newTestServer()

	// Stats are updated via s.stats directly (the interceptor calls these)
	for i := 0; i < 100; i++ {
		if i%3 == 0 {
			s.stats.RecordDenied()
		} else {
			s.stats.RecordAllowed()
		}
		s.RecordConnection(makeConn(uint64(i)), core.VerdictAllow, "")
	}

	stats, err := s.GetStatistics(context.Background(), &pb.StatsRequest{})
	if err != nil {
		t.Fatal(err)
	}

	expectedDenied := uint64(34)  // 0,3,6,...,99 = 34 numbers
	expectedAllowed := uint64(66) // 100 - 34
	if stats.TotalConnections != 100 {
		t.Fatalf("expected total 100, got %d", stats.TotalConnections)
	}
	if stats.Allowed != expectedAllowed {
		t.Fatalf("expected %d allowed, got %d", expectedAllowed, stats.Allowed)
	}
	if stats.Denied != expectedDenied {
		t.Fatalf("expected %d denied, got %d", expectedDenied, stats.Denied)
	}
	if stats.UptimeSeconds < 0 {
		t.Fatal("negative uptime")
	}
}

func TestHighRateBroadcastDoesNotBlock(t *testing.T) {
	s := newTestServer()

	const numSubscribers = 10
	const numEvents = 5000

	channels := make([]chan *pb.Event, numSubscribers)
	for i := 0; i < numSubscribers; i++ {
		ch := make(chan *pb.Event, 64)
		channels[i] = ch
		s.mu.Lock()
		s.nextSubID++
		s.subscribers[s.nextSubID] = ch
		s.mu.Unlock()
	}

	var received sync.WaitGroup
	for _, ch := range channels {
		received.Add(1)
		go func(c chan *pb.Event) {
			defer received.Done()
			count := 0
			timeout := time.After(5 * time.Second)
			for {
				select {
				case <-c:
					count++
				case <-timeout:
					return
				}
			}
		}(ch)
	}

	// Blast events as fast as possible — must not block the caller
	start := time.Now()
	for i := 0; i < numEvents; i++ {
		s.BroadcastDecided(makeConn(uint64(i)), core.VerdictAllow, "stress")
	}
	broadcastDuration := time.Since(start)

	// Force a final flush so subscribers receive everything
	s.flushBatch()

	// BroadcastDecided should return promptly even under load
	// 5s is generous — the real concern is infinite blocking
	if broadcastDuration > 5*time.Second {
		t.Fatalf("BroadcastDecided blocked for %v under high load", broadcastDuration)
	}

	received.Wait()
}

func TestWorkerPoolSemaphorePattern(t *testing.T) {
	poolSize := 4
	sem := make(chan struct{}, poolSize)
	var active int64
	var maxActive int64
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() {
				<-sem
				wg.Done()
			}()
			mu.Lock()
			active++
			if active > maxActive {
				maxActive = active
			}
			mu.Unlock()

			time.Sleep(time.Millisecond)

			mu.Lock()
			active--
			mu.Unlock()
		}()
	}

	wg.Wait()

	if maxActive > int64(poolSize) {
		t.Fatalf("worker pool exceeded size %d, saw %d concurrent", poolSize, maxActive)
	}
	if maxActive == 0 {
		t.Fatal("no concurrent workers ran")
	}
}

func TestConfigDrivenQueueAndPoolSizes(t *testing.T) {
	cfg := configPkg.Default()

	queueSize := cfg.EffectiveQueueSize()
	poolSize := cfg.EffectiveWorkerPoolSize()

	if queueSize < 4096 {
		t.Fatalf("expected queue size >= 4096, got %d", queueSize)
	}
	if poolSize < 8 || poolSize > 64 {
		t.Fatalf("expected pool size in [8, 64], got %d", poolSize)
	}
}
