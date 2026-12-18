package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 45 * time.Second
	pingPeriod = 20 * time.Second

	// closeStreamRemoved tells the client the stream is gone and it should
	// not reconnect.
	closeStreamRemoved = 4404
)

// clientMessage is a control message sent by the browser.
type clientMessage struct {
	Type string `json:"type"` // "pause", "resume" or "retry"
}

type statusMessage struct {
	Type   string `json:"type"`
	Status any    `json:"status"`
}

// streamSocket upgrades to a WebSocket and streams the camera to the viewer:
// binary messages are JPEG frames, text messages are JSON status updates.
func (s *Server) streamSocket(w http.ResponseWriter, r *http.Request) {
	st, ok := s.mgr.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "Stream not found")
		return
	}
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // the upgrader already replied
	}
	defer conn.Close()

	sub, err := st.Subscribe()
	if err != nil {
		closeWith(conn, closeStreamRemoved, "stream removed")
		return
	}
	defer st.Unsubscribe(sub)
	if r.URL.Query().Get("paused") == "1" {
		sub.SetPaused(true)
	}

	// Reader: handles control messages and keeps the read deadline fresh.
	conn.SetReadLimit(1024)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			_ = conn.SetReadDeadline(time.Now().Add(pongWait))
			var msg clientMessage
			if json.Unmarshal(data, &msg) != nil {
				continue
			}
			switch msg.Type {
			case "pause":
				sub.SetPaused(true)
			case "resume":
				sub.SetPaused(false)
				st.ResendLatest(sub)
			case "retry":
				st.RetryNow()
			}
		}
	}()

	// Writer: the only goroutine that writes to the connection.
	ping := time.NewTicker(pingPeriod)
	defer ping.Stop()
	for {
		select {
		case <-readerDone:
			return
		case <-sub.Done():
			closeWith(conn, closeStreamRemoved, "stream removed")
			return
		case frame := <-sub.Frames():
			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				return
			}
		case status := <-sub.Status():
			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := conn.WriteJSON(statusMessage{Type: "status", Status: status}); err != nil {
				return
			}
		case <-ping.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				return
			}
		}
	}
}

func closeWith(conn *websocket.Conn, code int, reason string) {
	_ = conn.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(code, reason), time.Now().Add(writeWait))
}
