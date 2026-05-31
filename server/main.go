package main

import (
	"log"
	"net/http"
)

func main() {
	roomManager := NewRoomManager()
	go roomManager.Run()

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		serveWebSocket(roomManager, w, r)
	})

	log.Println("HackBattle Server starting on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
