package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type signalingHub struct {
	mu    sync.RWMutex
	rooms map[string]map[string]*signalPeer
}

type signalPeer struct {
	room string
	id   string
	conn net.Conn
	mu   sync.Mutex
}

type signalMessage struct {
	Type string          `json:"type"`
	Room string          `json:"room,omitempty"`
	From string          `json:"from,omitempty"`
	To   string          `json:"to,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
	Time string          `json:"time,omitempty"`
}

func newSignalingHub() *signalingHub {
	return &signalingHub{rooms: make(map[string]map[string]*signalPeer)}
}

func signalHandler(w http.ResponseWriter, r *http.Request) {
	atomic.AddUint64(&requestCount, 1)

	room := strings.TrimSpace(r.URL.Query().Get("room"))
	peerID := strings.TrimSpace(r.URL.Query().Get("peer"))
	if room == "" || peerID == "" {
		http.Error(w, "room and peer query params are required", http.StatusBadRequest)
		return
	}

	conn, rw, err := upgradeWebSocket(w, r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	peer := &signalPeer{room: room, id: peerID, conn: conn}
	signalHub.join(peer)
	atomic.AddInt64(&wsConnections, 1)

	defer func() {
		signalHub.leave(peer)
		atomic.AddInt64(&wsConnections, -1)
		_ = conn.Close()
	}()

	_ = peer.send(signalMessage{
		Type: "joined",
		Room: room,
		From: "server",
		Data: mustRawJSON(map[string]any{
			"peer":  peerID,
			"peers": signalHub.peerIDs(room),
		}),
		Time: time.Now().Format(time.RFC3339Nano),
	})

	signalHub.broadcast(room, peerID, signalMessage{
		Type: "peer-joined",
		Room: room,
		From: peerID,
		Time: time.Now().Format(time.RFC3339Nano),
	})

	for {
		opcode, payload, err := readFrame(rw)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Printf("signal read failed: room=%s peer=%s err=%v", room, peerID, err)
			}
			return
		}

		switch opcode {
		case 0x1:
			msg := signalMessage{}
			if err := json.Unmarshal(payload, &msg); err != nil {
				_ = peer.send(signalMessage{Type: "error", From: "server", Data: mustRawJSON(map[string]string{"message": "invalid json"})})
				continue
			}
			if msg.Type == "" {
				msg.Type = "message"
			}
			msg.Room = room
			msg.From = peerID
			msg.Time = time.Now().Format(time.RFC3339Nano)
			signalHub.relay(msg)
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

func (h *signalingHub) join(peer *signalPeer) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.rooms[peer.room] == nil {
		h.rooms[peer.room] = make(map[string]*signalPeer)
	}
	if old := h.rooms[peer.room][peer.id]; old != nil {
		_ = old.conn.Close()
	}
	h.rooms[peer.room][peer.id] = peer
}

func (h *signalingHub) leave(peer *signalPeer) {
	h.mu.Lock()
	roomPeers := h.rooms[peer.room]
	if roomPeers == nil || roomPeers[peer.id] != peer {
		h.mu.Unlock()
		return
	}
	delete(roomPeers, peer.id)
	if len(roomPeers) == 0 {
		delete(h.rooms, peer.room)
	}
	h.mu.Unlock()

	h.broadcast(peer.room, peer.id, signalMessage{
		Type: "peer-left",
		Room: peer.room,
		From: peer.id,
		Time: time.Now().Format(time.RFC3339Nano),
	})
}

func (h *signalingHub) relay(msg signalMessage) {
	if msg.To != "" {
		h.sendTo(msg.Room, msg.To, msg)
		return
	}
	h.broadcast(msg.Room, msg.From, msg)
}

func (h *signalingHub) broadcast(room, exceptPeer string, msg signalMessage) {
	for _, peer := range h.snapshot(room) {
		if peer.id == exceptPeer {
			continue
		}
		_ = peer.send(msg)
	}
}

func (h *signalingHub) sendTo(room, peerID string, msg signalMessage) {
	h.mu.RLock()
	peer := h.rooms[room][peerID]
	h.mu.RUnlock()
	if peer != nil {
		_ = peer.send(msg)
	}
}

func (h *signalingHub) snapshot(room string) []*signalPeer {
	h.mu.RLock()
	defer h.mu.RUnlock()

	roomPeers := h.rooms[room]
	peers := make([]*signalPeer, 0, len(roomPeers))
	for _, peer := range roomPeers {
		peers = append(peers, peer)
	}
	return peers
}

func (h *signalingHub) peerIDs(room string) []string {
	h.mu.RLock()
	defer h.mu.RUnlock()

	roomPeers := h.rooms[room]
	ids := make([]string, 0, len(roomPeers))
	for id := range roomPeers {
		ids = append(ids, id)
	}
	return ids
}

func (h *signalingHub) roomCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.rooms)
}

func (h *signalingHub) peerCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()

	count := 0
	for _, peers := range h.rooms {
		count += len(peers)
	}
	return count
}

func (p *signalPeer) send(msg signalMessage) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return writeFrame(p.conn, 0x1, payload)
}

func mustRawJSON(value any) json.RawMessage {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return payload
}
