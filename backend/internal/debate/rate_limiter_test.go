package debate

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func startFakeRedis(t *testing.T) (*redis.Client, func(string) time.Duration) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake redis: %v", err)
	}

	var mu sync.Mutex
	counts := map[string]int{}
	ttls := map[string]time.Duration{}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					args, err := readRESPArray(r)
					if err != nil {
						return
					}
					if len(args) == 0 {
						continue
					}
					cmd := strings.ToUpper(args[0])
					switch cmd {
					case "HELLO":
						_, _ = c.Write([]byte("-ERR unknown command 'HELLO'\r\n"))
					case "PING":
						_, _ = c.Write([]byte("+PONG\r\n"))
					case "GET":
						mu.Lock()
						val, ok := counts[args[1]]
						mu.Unlock()
						if !ok {
							_, _ = c.Write([]byte("$-1\r\n"))
						} else {
							s := strconv.Itoa(val)
							_, _ = fmt.Fprintf(c, "$%d\r\n%s\r\n", len(s), s)
						}
					case "INCR":
						mu.Lock()
						counts[args[1]]++
						val := counts[args[1]]
						mu.Unlock()
						_, _ = fmt.Fprintf(c, ":%d\r\n", val)
					case "EXPIRE":
						sec, _ := strconv.Atoi(args[2])
						mu.Lock()
						ttls[args[1]] = time.Duration(sec) * time.Second
						mu.Unlock()
						_, _ = c.Write([]byte(":1\r\n"))
					default:
						_, _ = c.Write([]byte("+OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	client := redis.NewClient(&redis.Options{
		Addr:             ln.Addr().String(),
		Protocol:         2,
		DisableIndentity: true,
	})

	t.Cleanup(func() {
		_ = client.Close()
		_ = ln.Close()
	})

	getTTL := func(key string) time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return ttls[key]
	}

	return client, getTTL
}

func readRESPArray(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return strings.Fields(line), nil
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimSuffix(lenLine, "\r\n")
		if !strings.HasPrefix(lenLine, "$") {
			return nil, fmt.Errorf("unexpected RESP prefix: %q", lenLine)
		}
		size, err := strconv.Atoi(lenLine[1:])
		if err != nil {
			return nil, err
		}
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:size]))
	}
	return args, nil
}

func TestDefaultRateLimitConfig(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	if cfg.MaxVotes != 1 || cfg.MaxQuestions != 1 || cfg.MaxReactions != 5 {
		t.Fatalf("unexpected counts in default config: %+v", cfg)
	}
	if cfg.QuestionWindow != 15*time.Second || cfg.ReactionWindow != 10*time.Second {
		t.Fatalf("unexpected windows in default config: %+v", cfg)
	}
}

func TestRateLimiter_NilGuards(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cases := []struct {
		name string
		rl   *RateLimiter
	}{
		{name: "nil receiver", rl: nil},
		{name: "nil redis client", rl: &RateLimiter{rdb: nil, ctx: context.Background()}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if allowed, err := tc.rl.CheckQuestionRateLimit("d1", "s1", cfg); err == nil || allowed {
				t.Fatalf("CheckQuestionRateLimit = (%v, %v), want (false, err)", allowed, err)
			}
			if err := tc.rl.RecordQuestion("d1", "s1", cfg); err == nil {
				t.Fatal("RecordQuestion expected error, got nil")
			}
			if allowed, err := tc.rl.CheckReactionRateLimit("d1", "s1", cfg); err == nil || allowed {
				t.Fatalf("CheckReactionRateLimit = (%v, %v), want (false, err)", allowed, err)
			}
			if err := tc.rl.RecordReaction("d1", "s1", cfg); err == nil {
				t.Fatal("RecordReaction expected error, got nil")
			}
		})
	}
}

func TestRateLimiter_QuestionAndReactionLimits(t *testing.T) {
	client, getTTL := startFakeRedis(t)
	rl := &RateLimiter{rdb: client, ctx: context.Background()}
	cfg := RateLimitConfig{
		MaxQuestions:   1,
		MaxReactions:   2,
		QuestionWindow: 15 * time.Second,
		ReactionWindow: 10 * time.Second,
	}

	allowed, err := rl.CheckQuestionRateLimit("deb-1", "spec-1", cfg)
	if err != nil || !allowed {
		t.Fatalf("first CheckQuestionRateLimit = (%v, %v), want (true, nil)", allowed, err)
	}
	if err := rl.RecordQuestion("deb-1", "spec-1", cfg); err != nil {
		t.Fatalf("RecordQuestion: %v", err)
	}
	if got := getTTL("rate:question:deb-1:spec-1"); got != 15*time.Second {
		t.Fatalf("question TTL = %v, want 15s", got)
	}

	allowed, err = rl.CheckQuestionRateLimit("deb-1", "spec-1", cfg)
	if err != nil || allowed {
		t.Fatalf("second CheckQuestionRateLimit = (%v, %v), want (false, nil)", allowed, err)
	}

	for i := 0; i < 2; i++ {
		allowed, err = rl.CheckReactionRateLimit("deb-1", "spec-1", cfg)
		if err != nil || !allowed {
			t.Fatalf("CheckReactionRateLimit #%d = (%v, %v), want (true, nil)", i+1, allowed, err)
		}
		if err := rl.RecordReaction("deb-1", "spec-1", cfg); err != nil {
			t.Fatalf("RecordReaction #%d: %v", i+1, err)
		}
	}
	if got := getTTL("rate:reaction:deb-1:spec-1"); got != 10*time.Second {
		t.Fatalf("reaction TTL = %v, want 10s", got)
	}

	allowed, err = rl.CheckReactionRateLimit("deb-1", "spec-1", cfg)
	if err != nil || allowed {
		t.Fatalf("third CheckReactionRateLimit = (%v, %v), want (false, nil)", allowed, err)
	}
}
