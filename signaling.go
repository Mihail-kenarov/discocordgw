package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

// SignalingMessage represents a WebRTC signaling message
type SignalingMessage struct {
	Type      string          `json:"type"`               // "join", "leave", "offer", "answer", "ice-candidate", "user-joined", "user-left"
	ChannelID int64           `json:"channelId"`          // Voice channel ID
	UserID    string          `json:"userId,omitempty"`   // User sending the message
	TargetID  string          `json:"targetId,omitempty"` // Target user for offer/answer/ice
	Payload   json.RawMessage `json:"payload,omitempty"`  // SDP or ICE candidate data
}

// VoiceParticipant represents a user connected to a voice channel
type VoiceParticipant struct {
	UserID string
	Conn   *websocket.Conn
}

// VoiceRoom represents a voice channel with its participants
type VoiceRoom struct {
	ChannelID    int64
	Participants map[string]*VoiceParticipant
	mu           sync.RWMutex
}

// VoiceRoomManager manages all active voice rooms
type VoiceRoomManager struct {
	rooms map[int64]*VoiceRoom
	mu    sync.RWMutex
}

var (
	voiceManager = &VoiceRoomManager{
		rooms: make(map[int64]*VoiceRoom),
	}

	upgrader = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			// Allow connections from localhost for development
			return true
		},
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}
)

// GetOrCreateRoom gets an existing room or creates a new one
func (m *VoiceRoomManager) GetOrCreateRoom(channelID int64) *VoiceRoom {
	m.mu.Lock()
	defer m.mu.Unlock()

	if room, exists := m.rooms[channelID]; exists {
		return room
	}

	room := &VoiceRoom{
		ChannelID:    channelID,
		Participants: make(map[string]*VoiceParticipant),
	}
	m.rooms[channelID] = room
	return room
}

// GetRoom returns a room if it exists
func (m *VoiceRoomManager) GetRoom(channelID int64) *VoiceRoom {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rooms[channelID]
}

// CleanupRoom removes an empty room
func (m *VoiceRoomManager) CleanupRoom(channelID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if room, exists := m.rooms[channelID]; exists {
		room.mu.RLock()
		isEmpty := len(room.Participants) == 0
		room.mu.RUnlock()

		if isEmpty {
			delete(m.rooms, channelID)
		}
	}
}

// AddParticipant adds a user to the room
func (r *VoiceRoom) AddParticipant(userID string, conn *websocket.Conn) []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Get existing participants before adding new one
	existingUsers := make([]string, 0, len(r.Participants))
	for uid := range r.Participants {
		existingUsers = append(existingUsers, uid)
	}

	r.Participants[userID] = &VoiceParticipant{
		UserID: userID,
		Conn:   conn,
	}

	return existingUsers
}

// RemoveParticipant removes a user from the room
func (r *VoiceRoom) RemoveParticipant(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.Participants, userID)
}

// Broadcast sends a message to all participants except the sender
func (r *VoiceRoom) Broadcast(senderID string, msg SignalingMessage) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	data, err := json.Marshal(msg)
	if err != nil {
		fmt.Printf("[Voice] Failed to marshal broadcast message: %v\n", err)
		return
	}

	for _, p := range r.Participants {
		if p.UserID != senderID {
			if err := p.Conn.WriteMessage(websocket.TextMessage, data); err != nil {
				fmt.Printf("[Voice] Failed to send to %s: %v\n", p.UserID, err)
			}
		}
	}
}

// SendTo sends a message to a specific participant
func (r *VoiceRoom) SendTo(targetID string, msg SignalingMessage) error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if p, exists := r.Participants[targetID]; exists {
		data, err := json.Marshal(msg)
		if err != nil {
			return err
		}
		return p.Conn.WriteMessage(websocket.TextMessage, data)
	}
	return fmt.Errorf("target user %s not found in room", targetID)
}

// GetParticipantIDs returns all participant IDs in the room
func (r *VoiceRoom) GetParticipantIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids := make([]string, 0, len(r.Participants))
	for id := range r.Participants {
		ids = append(ids, id)
	}
	return ids
}

// handleVoiceSignaling handles WebSocket connections for voice channel signaling
func handleVoiceSignaling(c *gin.Context) {
	userID := c.GetHeader("X-User-ID")
	if userID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not authenticated"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		fmt.Printf("[Voice] WebSocket upgrade failed: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Printf("[Voice] User %s connected\n", userID)

	var currentRoom *VoiceRoom
	var currentChannelID int64

	// Cleanup on disconnect
	defer func() {
		if currentRoom != nil {
			currentRoom.RemoveParticipant(userID)
			currentRoom.Broadcast(userID, SignalingMessage{
				Type:      "user-left",
				ChannelID: currentChannelID,
				UserID:    userID,
			})
			voiceManager.CleanupRoom(currentChannelID)
			fmt.Printf("[Voice] User %s left channel %d\n", userID, currentChannelID)
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				fmt.Printf("[Voice] WebSocket error for user %s: %v\n", userID, err)
			}
			break
		}

		var msg SignalingMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			fmt.Printf("[Voice] Invalid message from %s: %v\n", userID, err)
			continue
		}

		msg.UserID = userID // Ensure sender ID is correct

		switch msg.Type {
		case "join":
			// Leave current room if any
			if currentRoom != nil {
				currentRoom.RemoveParticipant(userID)
				currentRoom.Broadcast(userID, SignalingMessage{
					Type:      "user-left",
					ChannelID: currentChannelID,
					UserID:    userID,
				})
				voiceManager.CleanupRoom(currentChannelID)
			}

			// Join new room
			currentChannelID = msg.ChannelID
			currentRoom = voiceManager.GetOrCreateRoom(currentChannelID)
			existingUsers := currentRoom.AddParticipant(userID, conn)

			fmt.Printf("[Voice] User %s joined channel %d (existing users: %v)\n", userID, currentChannelID, existingUsers)

			// Send list of existing participants to the new user
			participantsJSON, _ := json.Marshal(existingUsers)
			response := SignalingMessage{
				Type:      "joined",
				ChannelID: currentChannelID,
				UserID:    userID,
				Payload:   participantsJSON,
			}
			responseData, _ := json.Marshal(response)
			conn.WriteMessage(websocket.TextMessage, responseData)

			// Notify existing participants about the new user
			currentRoom.Broadcast(userID, SignalingMessage{
				Type:      "user-joined",
				ChannelID: currentChannelID,
				UserID:    userID,
			})

		case "leave":
			if currentRoom != nil {
				currentRoom.RemoveParticipant(userID)
				currentRoom.Broadcast(userID, SignalingMessage{
					Type:      "user-left",
					ChannelID: currentChannelID,
					UserID:    userID,
				})
				voiceManager.CleanupRoom(currentChannelID)
				currentRoom = nil
				currentChannelID = 0
				fmt.Printf("[Voice] User %s left channel\n", userID)
			}

		case "offer", "answer", "ice-candidate":
			// Forward to target user
			if currentRoom != nil && msg.TargetID != "" {
				if err := currentRoom.SendTo(msg.TargetID, msg); err != nil {
					fmt.Printf("[Voice] Failed to forward %s from %s to %s: %v\n", msg.Type, userID, msg.TargetID, err)
				} else {
					fmt.Printf("[Voice] Forwarded %s from %s to %s\n", msg.Type, userID, msg.TargetID)
				}
			}

		default:
			fmt.Printf("[Voice] Unknown message type from %s: %s\n", userID, msg.Type)
		}
	}
}

// getIceServers returns ICE server configuration for WebRTC
func getIceServers(c *gin.Context) {
	// Return Coturn server configuration
	// In production, you might want to generate time-limited credentials
	iceServers := []map[string]interface{}{
		{
			"urls": []string{
				"stun:localhost:3478",
			},
		},
		{
			"urls": []string{
				"turn:localhost:3478",
			},
			"username":   "discocord",
			"credential": "discocord123",
		},
	}

	c.JSON(http.StatusOK, gin.H{
		"iceServers": iceServers,
	})
}

// getVoiceParticipants returns the list of participants in a voice channel
func getVoiceParticipants(c *gin.Context) {
	channelIDStr := c.Param("channelId")
	var channelID int64
	fmt.Sscanf(channelIDStr, "%d", &channelID)

	room := voiceManager.GetRoom(channelID)
	if room == nil {
		c.JSON(http.StatusOK, gin.H{"participants": []string{}})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"participants": room.GetParticipantIDs(),
	})
}
