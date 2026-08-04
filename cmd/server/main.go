package main

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var startedAt = time.Now()
var requestCount uint64
var wsConnections int64

type apiResponse struct {
	Message string `json:"message"`
	Time    string `json:"time"`
}

type item struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

func main() {
	addr := flag.String("addr", envOrDefault("ADDR", ":8080"), "HTTP listen address")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("/", withMetrics(indexHandler))
	mux.HandleFunc("/healthz", withMetrics(healthHandler))
	mux.HandleFunc("/api/hello", withMetrics(helloHandler))
	mux.HandleFunc("/api/items", withMetrics(itemsHandler))
	mux.HandleFunc("/api/slow", withMetrics(slowHandler))
	mux.HandleFunc("/metrics", withMetrics(metricsHandler))
	mux.HandleFunc("/ws", wsHandler)

	server := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("server listening on %s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server failed: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func withMetrics(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		atomic.AddUint64(&requestCount, 1)
		next(w, r)
	}
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func helloHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		name = "k6"
	}
	writeJSON(w, http.StatusOK, apiResponse{
		Message: "hello, " + name,
		Time:    time.Now().Format(time.RFC3339),
	})
}

func itemsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items := make([]item, 10)
		for i := range items {
			items[i] = item{
				ID:        i + 1,
				Name:      fmt.Sprintf("dummy-item-%02d", i+1),
				CreatedAt: startedAt.Add(time.Duration(i) * time.Second),
			}
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		var payload struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		if strings.TrimSpace(payload.Name) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
			return
		}
		writeJSON(w, http.StatusCreated, item{
			ID:        rand.Intn(9000) + 1000,
			Name:      payload.Name,
			CreatedAt: time.Now(),
		})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func slowHandler(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || ms < 0 {
		ms = 250
	}
	if ms > 3000 {
		ms = 3000
	}
	time.Sleep(time.Duration(ms) * time.Millisecond)
	writeJSON(w, http.StatusOK, map[string]any{
		"delayMs": ms,
		"done":    true,
	})
}

func metricsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"uptimeSeconds": int(time.Since(startedAt).Seconds()),
		"httpRequests":  atomic.LoadUint64(&requestCount),
		"wsConnections": atomic.LoadInt64(&wsConnections),
	})
}

func wsHandler(w http.ResponseWriter, r *http.Request) {
	atomic.AddUint64(&requestCount, 1)

	conn, rw, err := upgradeWebSocket(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer conn.Close()
	atomic.AddInt64(&wsConnections, 1)
	defer atomic.AddInt64(&wsConnections, -1)

	for {
		opcode, payload, err := readFrame(rw)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Printf("websocket read failed: %v", err)
			}
			return
		}

		switch opcode {
		case 0x1:
			msg := string(payload)
			if msg == "ping" {
				msg = "pong"
			} else {
				msg = "echo: " + msg
			}
			if err := writeFrame(conn, 0x1, []byte(msg)); err != nil {
				log.Printf("websocket write failed: %v", err)
				return
			}
		case 0x8:
			_ = writeFrame(conn, 0x8, nil)
			return
		case 0x9:
			if err := writeFrame(conn, 0xA, payload); err != nil {
				return
			}
		}
	}
}

func upgradeWebSocket(w http.ResponseWriter, r *http.Request) (net.Conn, *bufio.ReadWriter, error) {
	if strings.ToLower(r.Header.Get("Upgrade")) != "websocket" {
		return nil, nil, errors.New("upgrade header must be websocket")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		return nil, nil, errors.New("missing Sec-WebSocket-Key")
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("websocket hijacking is not supported")
	}

	accept := websocketAccept(key)
	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return nil, nil, err
	}

	response := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := conn.Write([]byte(response)); err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return conn, rw, nil
}

func readFrame(r io.Reader) (byte, []byte, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(r, header); err != nil {
		return 0, nil, err
	}

	opcode := header[0] & 0x0F
	masked := header[1]&0x80 != 0
	length := uint64(header[1] & 0x7F)
	switch length {
	case 126:
		extended := make([]byte, 2)
		if _, err := io.ReadFull(r, extended); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(extended))
	case 127:
		extended := make([]byte, 8)
		if _, err := io.ReadFull(r, extended); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(extended)
	}

	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(r, maskKey[:]); err != nil {
			return 0, nil, err
		}
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return opcode, payload, nil
}

func websocketAccept(key string) string {
	const guid = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	sum := sha1.Sum([]byte(key + guid))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func writeFrame(w io.Writer, opcode byte, payload []byte) error {
	header := []byte{0x80 | opcode}
	length := len(payload)
	switch {
	case length < 126:
		header = append(header, byte(length))
	case length <= 65535:
		header = append(header, 126, byte(length>>8), byte(length))
	default:
		header = append(header, 127)
		extended := make([]byte, 8)
		binary.BigEndian.PutUint64(extended, uint64(length))
		header = append(header, extended...)
	}

	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

const indexHTML = `<!doctype html>
<html lang="ko">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>k6 Go Demo</title>
  <style>
    :root { color-scheme: light dark; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    body { margin: 0; background: #f4f6f8; color: #17202a; }
    main { max-width: 920px; margin: 0 auto; padding: 48px 20px; }
    header { margin-bottom: 28px; }
    h1 { font-size: clamp(2rem, 5vw, 4rem); margin: 0 0 12px; letter-spacing: 0; }
    p { line-height: 1.65; color: #44515f; }
    .grid { display: grid; gap: 16px; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); }
    .card { background: #fff; border: 1px solid #dce3ea; border-radius: 8px; padding: 18px; }
    code { background: #edf1f5; border-radius: 4px; padding: 2px 5px; }
    button { border: 0; border-radius: 6px; background: #0f766e; color: white; padding: 10px 14px; font-weight: 700; cursor: pointer; }
    pre { min-height: 100px; white-space: pre-wrap; background: #17202a; color: #e8f4f8; border-radius: 8px; padding: 16px; overflow: auto; }
    @media (prefers-color-scheme: dark) {
      body { background: #101418; color: #f2f5f7; }
      p { color: #b6c2cd; }
      .card { background: #161c22; border-color: #2b3540; }
      code { background: #26323d; }
    }
  </style>
</head>
<body>
  <main>
    <header>
      <h1>k6 Go Demo</h1>
      <p>REST API와 WebSocket 부하테스트를 로컬 또는 홈서버에서 바로 연습할 수 있는 더미 앱입니다.</p>
    </header>
    <section class="grid">
      <div class="card">
        <h2>REST</h2>
        <p><code>GET /api/hello</code>, <code>GET /api/items</code>, <code>POST /api/items</code>, <code>GET /api/slow?ms=250</code></p>
        <button onclick="callApi()">API 호출</button>
      </div>
      <div class="card">
        <h2>WebSocket</h2>
        <p><code>/ws</code>에 연결해서 <code>ping</code>을 보내면 <code>pong</code>을 돌려줍니다.</p>
        <button onclick="callWs()">WS 호출</button>
      </div>
      <div class="card">
        <h2>Metrics</h2>
        <p><code>/metrics</code>에서 요청 수와 현재 WebSocket 연결 수를 확인할 수 있습니다.</p>
        <button onclick="callMetrics()">Metrics 확인</button>
      </div>
    </section>
    <h2>결과</h2>
    <pre id="output">버튼을 눌러 테스트해보세요.</pre>
  </main>
  <script>
    const output = document.querySelector("#output");
    async function callApi() {
      const res = await fetch("/api/items");
      output.textContent = JSON.stringify(await res.json(), null, 2);
    }
    async function callMetrics() {
      const res = await fetch("/metrics");
      output.textContent = JSON.stringify(await res.json(), null, 2);
    }
    function callWs() {
      const scheme = location.protocol === "https:" ? "wss" : "ws";
      const socket = new WebSocket(scheme + "://" + location.host + "/ws");
      socket.onopen = () => socket.send("ping");
      socket.onmessage = event => {
        output.textContent = "WebSocket response: " + event.data;
        socket.close();
      };
      socket.onerror = () => output.textContent = "WebSocket error";
    }
  </script>
</body>
</html>`
