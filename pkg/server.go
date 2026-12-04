package pkg

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

// Message holds any communication message.
type Message struct {
	Item
	Method string `json:"method"`
}

// Server holds the server implementation.
type Server struct {
	store Store
	hub   *Hub
	http  *http.Server
}

// NewServer returns a new server.
func NewServer(store *Store, homeTempl *template.Template) *Server {
	globalCh := make(chan Message)
	hub := NewHub(globalCh)

	mux := http.NewServeMux()
	server := &Server{
		store: *store,
		hub:   hub,
		http:  &http.Server{Handler: mux},
	}

	// Start the clients hub, wait for any message.
	go hub.Start()

	// Listen on /ws to handle WebSocket messages.
	mux.HandleFunc("/ws", server.wsHandler(getWsUpgrader(), hub))

	// Health check endpoint for container orchestration.
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})

	// Serve HTML on root url
	mux.HandleFunc("/", server.home(homeTempl))

	return server
}

// Listen starts the HTTP server and blocks until it exits.
// It handles SIGTERM/SIGINT gracefully.
func (s *Server) Listen(addr *string) error {
	s.http.Addr = *addr
	fmt.Println("Listenning on http://0.0.0.0" + *addr)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)

	errCh := make(chan error, 1)
	go func() {
		if err := s.http.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case sig := <-quit:
		log.Printf("received %v, shutting down gracefully...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		s.hub.Stop()
		return s.http.Shutdown(ctx)
	}
}

func (s *Server) home(homeTempl *template.Template) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := homeTempl.Execute(w, nil); err != nil {
			log.Println(err)
		}
	}
}

func (s *Server) wsHandler(wsupgrader *websocket.Upgrader, hub *Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := wsupgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("failed to upgrade websocket: %v\n", err)
			http.Error(w, "WebSocket upgrade failed", http.StatusBadRequest)
			return
		}

		// new client instance
		client := NewClient(conn)

		// let the client handle quit/send/recv channels
		go client.Handle()

		// when client receive a message, call the eventHandler
		client.OnReceive(func(msg Message) {
			go s.eventHandler(client, msg)
		})

		// register the client in the hub
		hub.Register(client)

		client.send <- Message{
			Method: "Ping",
		}
	}
}

// handle message reception by a client
func (s *Server) eventHandler(c *Client, msg Message) {
	if msg.Method == "GetLists" {
		for _, list := range s.store.AllLists() {
			c.Send(Message{
				Method: "AddList",
				Item:   *list,
			})
		}
		return
	}

	if len(msg.Item.ListID) == 0 {
		fmt.Println(msg.Method, "called without listID")
		return
	}

	switch msg.Method {
	case "GetItems":
		c.listID = msg.ListID
		fmt.Println("client", c.ID, "use list", msg.ListID)
		for _, item := range s.store.FindAll(msg.ListID) {
			s.hub.sendToListClients(msg.ListID, Message{
				Method: "AddItem",
				Item:   *item,
			})
		}

	case "UpdateItem":
		fallthrough
	case "AddItem":
		item := s.store.Create(&msg.Item)
		if item == nil {
			return
		}
		s.hub.sendToListClients(msg.ListID, Message{
			Method: "AddItem",
			Item:   *item,
		})

	case "DeleteItem":
		err := s.store.Delete(msg.ListID, msg.ItemID)
		if err != nil {
			return
		}
		s.hub.sendToListClients(msg.ListID, Message{
			Method: "DeleteItem",
			Item:   msg.Item,
		})
	}
}

func getWsUpgrader() *websocket.Upgrader {
	return &websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     checkOrigin,
	}
}

// checkOrigin validates the WebSocket Origin header against the request host,
// preventing cross-site WebSocket hijacking (CSRF).
// Requests without an Origin header (native clients, curl) are allowed.
func checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return origin == "http://"+r.Host || origin == "https://"+r.Host
}
