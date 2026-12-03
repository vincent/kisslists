package pkg

import (
	"log"
	"sync"

	"github.com/gorilla/websocket"
)

type Hub struct {
	mu         sync.RWMutex
	clients    map[int]*Client
	broadcast  chan Message
	register   chan *Client
	deregister chan *Client
	quit       chan struct{}
}

// NewHub return a new clients hub
func NewHub(ch chan Message) *Hub {
	return &Hub{
		clients:    make(map[int]*Client),
		register:   make(chan *Client),
		deregister: make(chan *Client),
		quit:       make(chan struct{}),
		broadcast:  ch,
	}
}

func (h *Hub) Start() {
	for {
		select {
		case message := <-h.broadcast:
			h.mu.RLock()
			for _, client := range h.clients {
				client.Send(message)
			}
			h.mu.RUnlock()
		case client := <-h.register:
			h.push(client)
			go h.watchDisconnect(client)
		case client := <-h.deregister:
			h.delete(client)
		case _ = <-h.quit:
			return
		}
	}
}

// read each message received on the client connection
// and handle disconnect or route to the client recv channel
func (h *Hub) watchDisconnect(client *Client) {
	for {
		var msg Message
		err := client.conn.ReadJSON(&msg)
		if err != nil {
			if websocket.IsCloseError(err) {
				log.Println("client disconnected", client.ID)
			}
			client.Close()
			h.Deregister(client)
			return
		}
		client.Receive(msg)
	}
}

// Stop signals the hub to shut down.
func (h *Hub) Stop() {
	close(h.quit)
}

func (h *Hub) Register(c *Client) {
	log.Printf("client %d connected.\n", c.ID)
	h.register <- c
}

func (h *Hub) Deregister(c *Client) {
	log.Printf("client %d disconnected.\n", c.ID)
	h.deregister <- c
}

// Iter calls f for each connected client. Safe for concurrent use.
func (h *Hub) Iter(f func(*Client)) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.clients {
		f(client)
	}
}

func (h *Hub) push(client *Client) {
	h.mu.Lock()
	h.clients[client.ID] = client
	h.mu.Unlock()
}

func (h *Hub) delete(client *Client) {
	h.mu.Lock()
	delete(h.clients, client.ID)
	h.mu.Unlock()
}

func (h *Hub) sendToListClients(listID string, m Message) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, client := range h.clients {
		if client.listID == listID {
			client.Send(m)
		}
	}
}
