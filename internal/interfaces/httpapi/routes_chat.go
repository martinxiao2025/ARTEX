package httpapi

import "github.com/Autumn-27/artex/internal/interfaces/httpapi/perm"

// registerChatRoutes registers the chat routes on mux.
func (s *Server) registerChatRoutes(mux *apiMux) {
	// Inbound chat bridges, one per transport kind (telegram).
	s.handle(mux, "GET /api/chat-bridges", perm.Authenticated, s.chatBridgeList)
	s.handle(mux, "PUT /api/chat-bridges/{kind}", perm.Authenticated, s.chatBridgeSave)
	s.handle(mux, "POST /api/chat-bridges/{kind}/test", perm.Authenticated, s.chatBridgeTest)
	s.handle(mux, "GET /api/chat/mentions", perm.Authenticated, s.searchChatMentions)
	s.handle(mux, "POST /api/chat", perm.Authenticated, s.chat)
	s.handle(mux, "POST /api/chat/upload", perm.Authenticated, s.chatUpload) // upload method 1: files land in uploads/ under the conversation/task work dir
}
