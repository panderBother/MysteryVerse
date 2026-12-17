package realtime

import (
	"sync"

	"github.com/mysteryverse/mysteryverse/backend/internal/contracts"
)

const connectionQueueSize = 64

// outboundWriter is the subset of the connection writer used by pumps. It is
// an interface so registry tests can simulate slow or failing consumers.
type outboundWriter interface {
	WriteJSON(value any) error
}

// connectionState is one live WebSocket connection and its subscription state.
// Subscription membership is always re-checked against ticket claims before
// delivery; Redis channel names never grant authorization by themselves.
const messageAckWindow = 256

type connectionState struct {
	id      string
	claims  TicketClaims
	writer  outboundWriter
	control bool

	mu      sync.Mutex
	closed  bool
	streams map[contracts.WebSocketStream]string
	queue   chan contracts.WebSocketEnvelope

	roomSeq    uint64
	gameSeq    uint64
	hasRoomSeq bool
	hasGameSeq bool

	ackedIDs []string
	ackCount int
}

// TrackRoomSeq remembers the server-generated room snapshot boundary. It is
// only used to answer a client heartbeat and is never treated as authority.
func (c *connectionState) TrackRoomSeq(seq uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roomSeq = seq
	c.hasRoomSeq = true
}

// TrackGameSeq remembers the server-generated game snapshot boundary. It is
// only used to answer a client heartbeat and is never treated as authority.
func (c *connectionState) TrackGameSeq(seq uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gameSeq = seq
	c.hasGameSeq = true
}

// TrackMessageAck remembers a bounded recent ack window. Repeated ACKs are
// idempotent and do not advance the count. This is transport bookkeeping and
// never changes authoritative game state.
func (c *connectionState) TrackMessageAck(eventID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, acked := range c.ackedIDs {
		if acked == eventID {
			return false
		}
	}
	if len(c.ackedIDs) == messageAckWindow {
		copy(c.ackedIDs, c.ackedIDs[1:])
		c.ackedIDs[len(c.ackedIDs)-1] = eventID
	} else {
		c.ackedIDs = append(c.ackedIDs, eventID)
	}
	c.ackCount++
	return true
}

func (c *connectionState) ackedMessageCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ackCount
}

func (c *connectionState) trackedSequences() (roomSeq, gameSeq uint64, hasRoom, hasGame bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roomSeq, c.gameSeq, c.hasRoomSeq, c.hasGameSeq
}

// ConnectionRegistry keeps live connections for the push bridge. It is
// process-local: another instance never delivers to these connections.
type ConnectionRegistry struct {
	mu   sync.RWMutex
	cons map[string]*connectionState
}

func NewConnectionRegistry() *ConnectionRegistry {
	return &ConnectionRegistry{cons: map[string]*connectionState{}}
}

// Register adds a connection and starts its outbound pump.
func (r *ConnectionRegistry) Register(
	id string,
	claims TicketClaims,
	writer outboundWriter,
) *connectionState {
	state := &connectionState{
		id:      id,
		claims:  claims,
		writer:  writer,
		control: true,
		streams: map[contracts.WebSocketStream]string{},
		queue:   make(chan contracts.WebSocketEnvelope, connectionQueueSize),
	}
	r.mu.Lock()
	r.cons[id] = state
	r.mu.Unlock()
	go state.pump()
	return state
}

// Unregister removes a connection and returns the Redis channels it held so
// the caller can release them. The result reflects subscription streams that
// were actually attached.
func (r *ConnectionRegistry) Unregister(id string) *connectionState {
	r.mu.Lock()
	state := r.cons[id]
	delete(r.cons, id)
	r.mu.Unlock()
	if state != nil {
		state.close()
	}
	return state
}

// Enqueue delivers an already-authorized envelope to every connection whose
// ticket claims and explicit subscriptions match the stream. It returns the
// number of successful deliveries; a slow consumer is closed, not blocked.
func (r *ConnectionRegistry) Enqueue(
	stream contracts.WebSocketStream,
	streamID string,
	viewerUserID string,
	envelope contracts.WebSocketEnvelope,
) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	delivered := 0
	for _, state := range r.cons {
		if !state.matchesEnvelope(stream, streamID, viewerUserID, envelope) {
			continue
		}
		if state.enqueue(envelope) {
			delivered++
		}
	}
	return delivered
}

// RevokeUser closes every local connection owned by userID after delivering
// the final system control envelope. It returns the channels held by those
// connections so the bridge can release its subscriptions.
func (r *ConnectionRegistry) RevokeUser(
	userID string,
	envelope contracts.WebSocketEnvelope,
) (int, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delivered := 0
	channels := make([]string, 0)
	for connectionID, state := range r.cons {
		if state.claims.UserID != userID {
			continue
		}
		if state.revoke(envelope) {
			delivered++
		}
		channels = append(channels, state.channels()...)
		delete(r.cons, connectionID)
	}
	return delivered, channels
}

// Subscribe records that the connection explicitly subscribed to a stream
// instance. Delivery requires both this record and matching ticket claims.
func (c *connectionState) Subscribe(
	stream contracts.WebSocketStream,
	streamID string,
) {
	c.mu.Lock()
	c.streams[stream] = streamID
	c.mu.Unlock()
}

// subscribedStream returns the stream instance id under the registry read
// path. Callers must not mutate through this helper.
func (c *connectionState) subscribedStream(stream contracts.WebSocketStream) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.streams[stream]
}

func (c *connectionState) matches(
	stream contracts.WebSocketStream,
	streamID string,
	viewerUserID string,
) bool {
	switch stream {
	case contracts.WebSocketStreamRoom, contracts.WebSocketStreamRoomChat:
		return c.claims.RoomID != "" &&
			c.claims.RoomID == streamID &&
			c.subscribedStream(stream) == streamID
	case contracts.WebSocketStreamGame:
		return c.claims.GameID != "" &&
			c.claims.GameID == streamID &&
			c.claims.UserID != "" &&
			c.claims.UserID == viewerUserID &&
			c.subscribedStream(stream) == streamID
	default:
		return false
	}
}

func (c *connectionState) matchesEnvelope(
	stream contracts.WebSocketStream,
	streamID string,
	viewerUserID string,
	envelope contracts.WebSocketEnvelope,
) bool {
	switch stream {
	case contracts.WebSocketStreamAiProgress:
		return c.claims.AIJobID != "" &&
			c.claims.AIJobID == streamID &&
			(viewerUserID == "" || viewerUserID == c.claims.UserID) &&
			c.subscribedStream(stream) == streamID
	case contracts.WebSocketStreamAiStream:
		return c.claims.AIRunID != "" &&
			c.claims.AIRunID == streamID &&
			c.claims.GameID != "" &&
			envelope.GameID != nil &&
			string(*envelope.GameID) == c.claims.GameID &&
			viewerUserID == c.claims.UserID &&
			c.subscribedStream(stream) == streamID
	default:
		return c.matches(stream, streamID, viewerUserID)
	}
}

// enqueue drops the envelope into the bounded outbound queue. When the queue
// is full the connection is closed: a slow consumer must not block the push
// bridge or other connections. The client recovers via snapshot + REST.
func (c *connectionState) enqueue(envelope contracts.WebSocketEnvelope) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.queue <- envelope:
		return true
	default:
		c.closed = true
		close(c.queue)
		return false
	}
}

// close stops the pump after draining queued envelopes.
func (c *connectionState) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	close(c.queue)
}

// channels returns the Redis channels this connection held. It is used after
// unregister so ref-counted bridge subscriptions can be released.
func (c *connectionState) channels() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := make([]string, 0, len(c.streams)+1)
	if c.control {
		if channel, err := SystemControlChannel(c.claims.UserID); err == nil {
			result = append(result, channel)
		}
	}
	for stream, streamID := range c.streams {
		switch stream {
		case contracts.WebSocketStreamGame:
			channel, err := ViewerChannelFor(stream, streamID, c.claims.UserID)
			if err == nil {
				result = append(result, channel)
			}
		default:
			channel, err := ChannelFor(stream, streamID)
			if err == nil {
				result = append(result, channel)
			}
		}
	}
	return result
}

func (c *connectionState) pump() {
	for envelope := range c.queue {
		if err := c.writer.WriteJSON(envelope); err != nil {
			c.mu.Lock()
			if !c.closed {
				c.closed = true
				close(c.queue)
			}
			c.mu.Unlock()
			return
		}
	}
}

// revoke sends the final control signal and closes the local connection.
// If the writer cannot close the socket synchronously, the queued envelope is
// still delivered and the pump exits; callers recover via snapshot + REST.
func (c *connectionState) revoke(envelope contracts.WebSocketEnvelope) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	closer, canClose := c.writer.(connectionCloser)
	c.mu.Unlock()
	if canClose {
		c.mu.Lock()
		c.closed = true
		close(c.queue)
		c.mu.Unlock()
		_ = closer.CloseWith(envelope)
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case c.queue <- envelope:
		c.closed = true
		close(c.queue)
		return true
	default:
		c.closed = true
		close(c.queue)
		return false
	}
}
