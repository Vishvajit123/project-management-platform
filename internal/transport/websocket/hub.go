package websocket

import (
	"encoding/json"
	"sync"

	"github.com/gorilla/websocket"
)

type Hub struct {
	mu    sync.RWMutex
	rooms map[string]map[*websocket.Conn]struct{}
}

func NewHub() *Hub { return &Hub{rooms: map[string]map[*websocket.Conn]struct{}{}} }

func (h *Hub) Add(projectID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[projectID] == nil {
		h.rooms[projectID] = map[*websocket.Conn]struct{}{}
	}
	h.rooms[projectID][conn] = struct{}{}
}

func (h *Hub) Remove(projectID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.rooms[projectID]; !ok {
		return
	}
	delete(h.rooms[projectID], conn)
	if len(h.rooms[projectID]) == 0 {
		delete(h.rooms, projectID)
	}
}

func (h *Hub) Broadcast(projectID string, eventType string, payload any) {
	h.mu.RLock()
	room := h.rooms[projectID]
	h.mu.RUnlock()
	msg := map[string]any{"type": eventType, "payload": payload}
	raw, _ := json.Marshal(msg)
	for conn := range room {
		_ = conn.WriteMessage(websocket.TextMessage, raw)
	}
}
