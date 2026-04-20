package httpapi

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type webSocketConn struct {
	conn net.Conn
	rw   *bufio.ReadWriter
	mu   sync.Mutex
}

type roomEvent struct {
	Type      string         `json:"type"`
	RoomID    string         `json:"room_id"`
	Timestamp string         `json:"timestamp"`
	Data      map[string]any `json:"data,omitempty"`
}

type roomEventHub struct {
	mu   sync.RWMutex
	subs map[string]map[chan roomEvent]struct{}
}

func newRoomEventHub() *roomEventHub {
	return &roomEventHub{subs: make(map[string]map[chan roomEvent]struct{})}
}

func (h *roomEventHub) subscribe(roomID string) chan roomEvent {
	ch := make(chan roomEvent, 16)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[roomID] == nil {
		h.subs[roomID] = make(map[chan roomEvent]struct{})
	}
	h.subs[roomID][ch] = struct{}{}
	return ch
}

func (h *roomEventHub) unsubscribe(roomID string, ch chan roomEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	subs := h.subs[roomID]
	if subs == nil {
		return
	}
	delete(subs, ch)
	if len(subs) == 0 {
		delete(h.subs, roomID)
	}
}

func (s *Server) handleRoomEventsWebSocket(w http.ResponseWriter, r *http.Request, roomID string) {
	conn, rw, err := upgradeToWebSocket(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	wsc := &webSocketConn{conn: conn, rw: rw}
	defer wsc.conn.Close()

	sub := s.roomEvents.subscribe(roomID)
	defer s.roomEvents.unsubscribe(roomID, sub)

	connected := map[string]any{"type": "connected", "room_id": roomID, "timestamp": time.Now().UTC().Format(time.RFC3339)}
	if err := writeWebSocketJSONFrame(wsc, connected); err != nil {
		return
	}

	readErrCh := make(chan error, 1)
	go func() {
		readErrCh <- handleWebSocketControlFrames(wsc)
	}()
	pingTicker := time.NewTicker(25 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-readErrCh:
			return
		case event := <-sub:
			if err := writeWebSocketJSONFrame(wsc, event); err != nil {
				return
			}
		case <-pingTicker.C:
			if err := writeWebSocketControlFrame(wsc, 0x9, []byte("keepalive")); err != nil {
				return
			}
		}
	}
}

func upgradeToWebSocket(w http.ResponseWriter, r *http.Request) (net.Conn, *bufio.ReadWriter, error) {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return nil, nil, fmt.Errorf("not a websocket upgrade request")
	}
	if !strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		return nil, nil, fmt.Errorf("missing websocket connection upgrade header")
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, nil, fmt.Errorf("missing websocket key")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("websocket hijack unsupported")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, nil, fmt.Errorf("websocket hijack failed: %w", err)
	}
	accept := computeWebSocketAccept(key)
	response := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := rw.WriteString(response); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("write websocket handshake: %w", err)
	}
	if err := rw.Flush(); err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("flush websocket handshake: %w", err)
	}
	return conn, rw, nil
}

func computeWebSocketAccept(key string) string {
	h := sha1.New()
	h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func writeWebSocketJSONFrame(wsc *webSocketConn, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err := writeWebSocketTextFrame(wsc, encoded); err != nil {
		return err
	}
	return nil
}

func writeWebSocketTextFrame(wsc *webSocketConn, payload []byte) error {
	return writeWebSocketFrame(wsc, 0x1, payload)
}

func writeWebSocketControlFrame(wsc *webSocketConn, opcode byte, payload []byte) error {
	if len(payload) > 125 {
		payload = payload[:125]
	}
	return writeWebSocketFrame(wsc, opcode, payload)
}

func writeWebSocketFrame(wsc *webSocketConn, opcode byte, payload []byte) error {
	header := []byte{0x80 | (opcode & 0x0f)}
	length := len(payload)
	switch {
	case length <= 125:
		header = append(header, byte(length))
	case length <= 65535:
		header = append(header, 126)
		ext := make([]byte, 2)
		binary.BigEndian.PutUint16(ext, uint16(length))
		header = append(header, ext...)
	default:
		header = append(header, 127)
		ext := make([]byte, 8)
		binary.BigEndian.PutUint64(ext, uint64(length))
		header = append(header, ext...)
	}
	wsc.mu.Lock()
	defer wsc.mu.Unlock()
	if _, err := wsc.rw.Write(header); err != nil {
		return err
	}
	if _, err := wsc.rw.Write(payload); err != nil {
		return err
	}
	return wsc.rw.Flush()
}

func handleWebSocketControlFrames(wsc *webSocketConn) error {
	for {
		opcode, payload, err := readWebSocketFrame(wsc.rw.Reader)
		if err != nil {
			return err
		}
		switch opcode {
		case 0x8: // close
			_ = writeWebSocketControlFrame(wsc, 0x8, payload)
			return io.EOF
		case 0x9: // ping
			if err := writeWebSocketControlFrame(wsc, 0xA, payload); err != nil {
				return err
			}
		case 0xA: // pong
			continue
		default:
			continue
		}
	}
}

func readWebSocketFrame(br *bufio.Reader) (byte, []byte, error) {
	first, err := br.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	second, err := br.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	opcode := first & 0x0f
	masked := (second & 0x80) != 0
	length := int64(second & 0x7f)
	if length == 126 {
		ext := make([]byte, 2)
		if _, err := io.ReadFull(br, ext); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint16(ext))
	} else if length == 127 {
		ext := make([]byte, 8)
		if _, err := io.ReadFull(br, ext); err != nil {
			return 0, nil, err
		}
		length = int64(binary.BigEndian.Uint64(ext))
	}
	if length < 0 || length > 1<<20 {
		return 0, nil, fmt.Errorf("websocket frame too large")
	}
	maskKey := []byte(nil)
	if masked {
		maskKey = make([]byte, 4)
		if _, err := io.ReadFull(br, maskKey); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(br, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return opcode, payload, nil
}

func (h *roomEventHub) publish(roomID, eventType string, data map[string]any) {
	if h == nil {
		return
	}
	event := roomEvent{
		Type:      eventType,
		RoomID:    roomID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data:      data,
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[roomID] {
		select {
		case ch <- event:
		default:
		}
	}
}

func (s *Server) publishRoomChanged(roomID, action string) {
	if s == nil || s.roomEvents == nil {
		return
	}
	payload := map[string]any{"action": action}
	s.roomEvents.publish(roomID, "room.changed", payload)
}

func (s *Server) publishRoomDeleted(roomID string) {
	if s == nil || s.roomEvents == nil {
		return
	}
	s.roomEvents.publish(roomID, "room.deleted", nil)
}

func (s *Server) handleRoomEvents(w http.ResponseWriter, r *http.Request, roomID string) {
	if s.requireMethod(w, r, http.MethodGet) {
		return
	}
	if s.roomEvents == nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("realtime events unavailable"))
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		s.handleRoomEventsWebSocket(w, r, roomID)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("streaming unsupported"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	sub := s.roomEvents.subscribe(roomID)
	defer s.roomEvents.unsubscribe(roomID, sub)

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case event := <-sub:
			encoded, err := json.Marshal(event)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", encoded); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
