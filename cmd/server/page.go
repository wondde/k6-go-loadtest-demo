package main

const indexHTML = `<!doctype html>
<html lang="ko">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>k6 Go Demo</title>
  <style>
    :root { color-scheme: light dark; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    body { margin: 0; background: #f4f6f8; color: #17202a; }
    main { max-width: 1040px; margin: 0 auto; padding: 48px 20px; }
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
      <p>REST API and WebSocket load testing demo for local or home-server practice.</p>
    </header>
    <section class="grid">
      <div class="card">
        <h2>REST</h2>
        <p><code>GET /api/hello</code>, <code>GET /api/items</code>, <code>POST /api/items</code>, <code>GET /api/slow?ms=250</code></p>
        <button onclick="callApi()">Call API</button>
      </div>
      <div class="card">
        <h2>WebSocket</h2>
        <p>Connect to <code>/ws</code> and send <code>ping</code> to receive <code>pong</code>.</p>
        <button onclick="callWs()">Call WS</button>
      </div>
      <div class="card">
        <h2>Metrics</h2>
        <p>Use <code>/metrics</code> to check request count and active WebSocket connections.</p>
        <button onclick="callMetrics()">Check Metrics</button>
      </div>
      <div class="card">
        <h2>P2P Signal</h2>
        <p>Open <code>/signal?room=demo&peer=browser</code> and relay JSON messages to peers in the same room.</p>
        <button onclick="callSignal()">Call Signal</button>
      </div>
    </section>
    <h2>Result</h2>
    <pre id="output">Click a button to test.</pre>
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
    function callSignal() {
      const scheme = location.protocol === "https:" ? "wss" : "ws";
      const peer = "browser-" + Math.floor(Math.random() * 10000);
      const socket = new WebSocket(scheme + "://" + location.host + "/signal?room=demo&peer=" + peer);
      const messages = [];
      socket.onopen = () => {
        socket.send(JSON.stringify({ type: "input", data: { x: 12, y: 8 } }));
      };
      socket.onmessage = event => {
        messages.push(JSON.parse(event.data));
        output.textContent = JSON.stringify(messages, null, 2);
      };
      socket.onerror = () => output.textContent = "Signal WebSocket error";
      socket.onclose = () => {
        if (messages.length === 0) output.textContent = "Signal socket closed";
      };
      setTimeout(() => socket.close(), 3000);
    }
  </script>
</body>
</html>`
