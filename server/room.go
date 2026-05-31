package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	SendBufferSize     = 2048
	WriteBufferSize    = 8192
	ReadBufferSize     = 8192
	CodeBatchInterval  = 50 * time.Millisecond
	MaxCodeBatchSize   = 20
	MaxCommandRate     = 100 * time.Millisecond
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  ReadBufferSize,
	WriteBufferSize: WriteBufferSize,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

type Connection struct {
	ws          *websocket.Conn
	send        chan []byte
	Player      *Player
	codeBuffer  []CodeLine
	codeTimer   *time.Timer
	codeMu      sync.Mutex
	lastCommand time.Time
	stats       ConnStats
}

type ConnStats struct {
	DroppedMessages uint64
	SentMessages    uint64
	Backpressure    bool
}

type RoomManager struct {
	rooms    map[string]*Room
	register chan *Connection
	mu       sync.Mutex
}

func NewRoomManager() *RoomManager {
	return &RoomManager{
		rooms:    make(map[string]*Room),
		register: make(chan *Connection),
	}
}

func (rm *RoomManager) Run() {
	for {
		select {
		case conn := <-rm.register:
			rm.handleConnection(conn)
		}
	}
}

func (rm *RoomManager) handleConnection(conn *Connection) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	for _, room := range rm.rooms {
		if !room.IsFull() {
			player := NewPlayer(generateID(), "Player2", conn)
			room.AddPlayer(player)
			conn.Player = player
			room.Start()
			return
		}
	}

	roomID := generateID()
	room := NewRoom(roomID)
	rm.rooms[roomID] = room
	
	player := NewPlayer(generateID(), "Player1", conn)
	room.AddPlayer(player)
	conn.Player = player
}

func (c *Connection) readPump() {
	defer func() {
		c.ws.Close()
	}()

	for {
		_, message, err := c.ws.ReadMessage()
		if err != nil {
			break
		}

		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		if msgType, ok := msg["type"].(string); ok {
			switch msgType {
			case "command":
				if cmd, ok := msg["command"].(string); ok && c.Player != nil && c.Player.Room != nil {
					now := time.Now()
					if now.Sub(c.lastCommand) < MaxCommandRate {
						c.SendCode(CodeLine{
							Text:  "[RATE LIMIT] Command too fast, please wait...",
							Color: "yellow",
						})
						continue
					}
					c.lastCommand = now
					go c.Player.Room.ExecuteCommand(c.Player, cmd)
				}
			}
		}
	}
}

func (c *Connection) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.ws.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				c.write(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.write(websocket.TextMessage, message); err != nil {
				return
			}
			c.stats.SentMessages++
			c.stats.Backpressure = len(c.send) > SendBufferSize*3/4
		case <-ticker.C:
			if err := c.write(websocket.PingMessage, []byte{}); err != nil {
				return
			}
		}
	}
}

func (c *Connection) write(mt int, payload []byte) error {
	c.ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.ws.WriteMessage(mt, payload)
}

func (c *Connection) Send(data []byte) {
	select {
	case c.send <- data:
	default:
		c.stats.DroppedMessages++
		if len(c.send) > 0 {
			<-c.send
			c.send <- data
		}
	}
}

func (c *Connection) SendCode(line CodeLine) {
	c.codeMu.Lock()
	defer c.codeMu.Unlock()

	c.codeBuffer = append(c.codeBuffer, line)

	if len(c.codeBuffer) >= MaxCodeBatchSize {
		c.flushCodeBuffer()
		return
	}

	if c.codeTimer == nil {
		c.codeTimer = time.AfterFunc(CodeBatchInterval, func() {
			c.codeMu.Lock()
			c.flushCodeBuffer()
			c.codeMu.Unlock()
		})
	}
}

func (c *Connection) flushCodeBuffer() {
	if len(c.codeBuffer) == 0 {
		return
	}

	if c.codeTimer != nil {
		c.codeTimer.Stop()
		c.codeTimer = nil
	}

	data, _ := json.Marshal(map[string]interface{}{
		"type":  "code_batch",
		"codes": c.codeBuffer,
	})

	c.codeBuffer = c.codeBuffer[:0]
	c.Send(data)
}

func serveWebSocket(rm *RoomManager, w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	conn := &Connection{
		ws:         ws,
		send:       make(chan []byte, SendBufferSize),
		codeBuffer: make([]CodeLine, 0, MaxCodeBatchSize),
	}

	rm.register <- conn

	go conn.writePump()
	conn.readPump()
}

func generateID() string {
	b := make([]byte, 8)
	for i := range b {
		b[i] = byte(time.Now().UnixNano() % 256)
	}
	return string(b)
}
